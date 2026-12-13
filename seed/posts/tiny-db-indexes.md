---
title: "Building a tiny database, part 2: indexes"
description: Keep a map from each key to where its latest record starts, and reads stop scanning.
tags: [databases, go]
status: published
published_at: 2026-06-25
---

[Part 1](/blog/tiny-db-a-log-is-all-you-need) left us with reads that scan the whole log. The fix
is an *index*: a map in memory from each key to the byte offset of its newest record.

```go
type DB struct {
	log   *os.File
	index map[string]int64 // key → offset of its newest record
	end   int64            // where the next record goes
}

func (db *DB) Set(key, value string) error {
	rec := fmt.Sprintf("%s=%s\n", key, value)
	if _, err := db.log.WriteAt([]byte(rec), db.end); err != nil {
		return err
	}
	db.index[key] = db.end
	db.end += int64(len(rec))
	return nil
}
```

On start-up we read the log once, front to back, and fill in the map. After that, a read is one
map lookup and one seek.

## What it costs

| Operation | Part 1     | Part 2          | Note                          |
|-----------|------------|-----------------|-------------------------------|
| `Set`     | O(1)       | O(1)            | plus a map update             |
| `Get`     | O(n)       | O(1)            | one seek                      |
| Start-up  | nothing    | O(n)            | the index is rebuilt          |
| Memory    | nothing    | one entry a key | every key must fit in RAM     |

The last row is the catch. A hash index needs every key in memory. That's fine for millions of
short keys and hopeless for billions of long ones, which is why real systems reach for sorted
files and trees. We'll stay with the map: [part 3](/blog/tiny-db-compaction) has a different
problem to solve first, which is that the log never stops growing.
