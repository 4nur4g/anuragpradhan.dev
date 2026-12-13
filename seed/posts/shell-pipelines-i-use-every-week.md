---
title: Shell pipelines I use every week
description: Small programs joined by pipes answer most questions about a log file faster than opening it.
tags: [terminal, tooling]
status: published
published_at: 2026-09-03
---

A pipeline is a row of small programs, each reading what the last one wrote. None of them knows
about the others, and that's the point: you can build the question one step at a time, and check
each step's output before adding the next.

![Four commands joined by pipes: cat, grep, cut, and sort with uniq](./images/shell-pipeline.svg "Each step reads the last one's output; nothing is written to disk.")

## Which pages fail most?

```sh
grep ' 500 ' access.log | cut -d' ' -f7 | sort | uniq -c | sort -rn | head
```

Read it left to right: the lines with a 500 status, just the path, sorted so duplicates sit
together, counted, then sorted by count. `head` keeps the top ten.

## What changed between two runs?

```sh
diff <(sort run-1.txt) <(sort run-2.txt)
```

`<( … )` hands a command's output to another command as if it were a file. Sorting both first
means the diff shows real differences, not reorderings.

## The one that doesn't fit on a line

Sometimes a pipeline grows until it's a program, and that's the moment to stop and write a script.
This is past that moment, kept here as a warning:

```sh
find . -name '*.log' -mtime -7 -print0 | xargs -0 grep -h 'timeout after' | sed -E 's/.*request_id=([a-f0-9-]+).*duration=([0-9]+)ms.*/\2 \1/' | sort -rn | awk '$1 > 5000 { print; n++ } END { print n " slow requests" > "/dev/stderr" }' | head -20
```

[Next: a small Makefile goes a long way](/blog/a-small-makefile-goes-a-long-way).
