---
title: Reading strace output without panic
description: Thousands of lines a second, and almost all of them boring. How to find the one that isn't.
tags: [terminal, tooling]
status: published
published_at: 2026-10-15
---

`strace` shows every system call a program makes. The first time you run it, the screen fills
faster than you can read and it feels like noise. It isn't: it's the most honest account there is
of what a program is actually doing.

```text
openat(AT_FDCWD, "/etc/app/config.toml", O_RDONLY) = -1 ENOENT (No such file or directory)
openat(AT_FDCWD, "/home/app/.config/app/config.toml", O_RDONLY) = 3
read(3, "port = 8080\n", 4096)          = 12
connect(4, {sa_family=AF_INET, sin_port=htons(5432), …}, 16) = -1 ECONNREFUSED (Connection refused)
```

Four lines, and the story is all there: it looked for its config in two places, found the second,
and then couldn't reach the database.

## The calls worth knowing

| Call              | What it means                       | Look for                     |
|-------------------|-------------------------------------|------------------------------|
| `openat`          | opening a file                      | `ENOENT`: the wrong path     |
| `connect`         | opening a network connection        | `ECONNREFUSED`, timeouts     |
| `read` / `write`  | moving bytes                        | sizes, and what's in them    |
| `futex`           | waiting on a lock                   | long waits                   |
| `execve`          | starting another program            | the arguments it was given   |

## Filters

- `strace -e trace=openat,connect ./app` shows only those calls.
- `strace -f` follows child processes and threads, which you almost always want.
- `strace -T` adds how long each call took, the quickest way to find what's slow.
