---
title: "Building a tiny database, part 4: crash recovery and the fsync question"
description: >-
  A write that returned successfully isn't necessarily on disk. This part follows a record from
  your program to the platter, looks at what can be lost on the way, and makes the tiny database
  survive a pulled plug: checksums, a recovery scan on start-up, and a careful choice about when
  to call fsync.
tags: [databases, storage, go]
status: published
published_at: 2026-08-20
---

So far the tiny database has assumed that the machine it runs on never stops unexpectedly. Every
`Set` appends a record, the index points at it, and a later `Get` finds it. That's a fine
assumption for a laptop demo and a terrible one for anything else. Machines lose power, kernels
panic, containers are killed without warning. This part is about what's left on disk when that
happens, and how to start up again with a database that is *correct*, even if it's missing the very
last write.

It's the longest part of the series, because the honest answer to "is my data safe?" has several
layers, and each one hides behind the one before it.

## Where a write actually goes

When our code calls `WriteAt`, the bytes don't go to the disk. They go to the operating system,
which copies them into its *page cache*, a region of memory it uses to make file access fast, and
returns at once. The program carries on, believing the write has happened. Some time later, often
within thirty seconds or so, the kernel writes the dirty pages out to the device. The device, in
turn, may hold them in its own volatile cache before they reach durable storage.

That gives us a chain with at least three places a record can be:

1. In our process's memory, before the system call.
2. In the kernel's page cache, after `write` returns.
3. On the storage device, which itself has:
   - a volatile write cache, fast and lost on power failure, and
   - the durable medium, the only place that survives a pulled plug.

A crash of *our process* loses only the first. The kernel still has the data and will write it.
A crash of *the machine* can lose the first two, and the third if the device lies about having
flushed its cache, which cheap devices have been known to do.

### What "returned successfully" means

It's worth being precise, because the words are slippery. A successful `write` means the kernel
accepted the bytes. It says nothing about the disk. A successful `fsync` means the kernel has
asked the device to make everything written to that file so far durable, and the device said it
has. That's the strongest promise a program can get, and it's only as good as the device's word.

### The long line

Here's the whole sequence as a trace, deliberately unwrapped so it scrolls sideways on a narrow screen:

```text
14:02:11.001 set(k=user:42, v=…) → write(fd=3, buf=0x7ff…, len=61) = 61 → page cache dirty → (no fsync yet) → return OK to caller → caller tells the user "saved"
```

Everything after "page cache dirty" is the gap this part is about.

## What a crash leaves behind

Suppose the power goes out while the tiny database is appending a record. What's in the file when
the machine comes back? Any of these:

- Everything up to the previous record, and nothing of the new one.
- Everything, including the whole new record.
- Everything up to the previous record, then **part** of the new one: a *torn write*.
- In the worst case, on some file systems, a region of zeros or garbage at the end of the file,
  where the file's length was updated before its contents.

The first two are fine. The last two are the problem: a reader that trusts the file will either
choke on a half record or, worse, read garbage as if it were data.

> The disk doesn't promise that a write is all-or-nothing. If you need all-or-nothing, you have to
> build it yourself, out of pieces that can each be checked.

## Making records checkable

The fix is to make every record say how long it is and what it should contain, so that a reader
can tell a whole record from a torn one. Each record becomes a small header followed by the data:

| Field     | Size     | What it's for                                   |
|-----------|----------|-------------------------------------------------|
| checksum  | 4 bytes  | CRC-32 of everything after it                   |
| length    | 4 bytes  | how many bytes of key and value follow          |
| key size  | 2 bytes  | where the key ends and the value begins         |
| key       | variable | the key                                         |
| value     | variable | the value, or nothing for a tombstone           |

In Go:

```go
func encode(key, value []byte) []byte {
	body := make([]byte, 2+len(key)+len(value))
	binary.LittleEndian.PutUint16(body, uint16(len(key)))
	copy(body[2:], key)
	copy(body[2+len(key):], value)

	rec := make([]byte, 8+len(body))
	binary.LittleEndian.PutUint32(rec[4:], uint32(len(body)))
	copy(rec[8:], body)
	binary.LittleEndian.PutUint32(rec, crc32.ChecksumIEEE(rec[4:]))
	return rec
}
```

And the same check written in C, as you'd find it in a storage engine that predates Go:

```c
static int record_ok(const uint8_t *rec, size_t avail) {
    if (avail < 8) return 0;                      /* not even a header */
    uint32_t len = le32(rec + 4);
    if (len > avail - 8) return 0;                /* torn: body cut short */
    return crc32(rec + 4, len + 4) == le32(rec);  /* garbage or a whole record */
}
```

A record whose checksum doesn't match is treated as if it was never written. Since the log is
append-only, a bad record can only be at the very end, where the crash happened.

## Recovering on start-up

The start-up scan from [part 2](/blog/tiny-db-indexes), the one that rebuilds the index, now does
double duty. It reads records front to back, and at the first record that fails its check it
stops, and truncates the file at that point:

```go
func recover(f *os.File) (index map[string]int64, end int64, err error) {
	index = map[string]int64{}
	r := bufio.NewReader(f)
	for {
		key, size, err := next(r)
		if errors.Is(err, io.EOF) || errors.Is(err, errTorn) {
			break // everything before end is whole
		}
		if err != nil {
			return nil, 0, err
		}
		index[string(key)] = end
		end += size
	}
	return index, end, f.Truncate(end)
}
```

Truncating matters. Without it, the next append would land *after* the torn bytes, and the scan
after the next crash would stop at the torn record and never see anything written since.

### Testing it without pulling plugs

You don't need to yank cables to test this. Write a log, then cut it at every possible length and
check that recovery gives a sensible database each time:

```sh
for n in $(seq 1 "$(stat -f%z data.log)"); do
  head -c "$n" data.log > /tmp/cut.log && ./tinydb check /tmp/cut.log || echo "failed at $n bytes"
done
```

Every cut should recover to some prefix of the writes, never to an error and never to garbage.

## The fsync question

Checksums make the database *consistent* after a crash: it never reads garbage. They don't make it
*durable*: a write the caller was told had succeeded can still vanish if it was only in the page
cache. Durability needs `fsync`, and `fsync` is slow, often a few milliseconds on an SSD and far
more on a spinning disk, because it waits for the device.

There are three common answers, and each is right for someone:

- **fsync every write.** Nothing acknowledged is ever lost. Throughput is bounded by the device's
  flush latency, so a few hundred writes a second.
- **fsync on a timer**, say every 100 ms. Up to 100 ms of acknowledged writes can be lost.
  Throughput is limited by the disk's bandwidth instead.
- **Group commit.** Writers that arrive while a flush is in progress wait for the next one, and
  one `fsync` covers all of them. Each writer waits a little; nothing acknowledged is lost; and
  under load, throughput climbs because flushes are shared.

![Latency per write by batch size: falling steeply from batches of one to batches of eight, then levelling off](./images/batch-latency.png "Batching writes into one fsync: most of the gain comes early.")

Group commit is what most serious databases do, and the chart shows why: the first few writers
sharing a flush buy almost all of the improvement.

### A note on directories

One more trap. When the tiny database creates a new segment file, `fsync` on the file makes its
contents durable, but not the *directory entry* that names it. After a crash the file can be
complete and unfindable. The fix is to `fsync` the directory too, after creating or renaming a
file in it. It's easy to forget, and it's the kind of bug that shows up once a year.

## What we've built

Across four parts, the tiny database has become:

1. An append-only log, readable with `less`.
2. With an in-memory index, so reads are one seek.
3. Split into segments that are compacted in the background.
4. With checksummed records, a recovery scan that truncates a torn tail, and group commit for
   durable writes that are still fast.

That's most of the skeleton of a real log-structured store. What's missing is the hard, slow
work: sorted segments for keys that don't fit in memory, concurrency, replication, and years of
fixing the bugs that only appear under load. But none of those change the core idea, which is
still the one from [part 1](/blog/tiny-db-a-log-is-all-you-need): write things down in order, and
never change what you wrote.
