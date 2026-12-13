---
title: "Building a tiny database, part 1: a log is all you need"
description: The simplest storage engine that works is a file you only ever append to. Here's one in about forty lines of Go.
tags: [databases, go]
status: published
published_at: 2026-06-04
---

Most databases, underneath the query planner and the network protocol, have the same humble idea
at their core: write things down in order and never change what you wrote. This series builds a
toy key-value store around that idea, one piece at a time. It isn't meant for real data. It's meant
to make the real thing less mysterious.

## The whole idea

A write appends a record, `key=value`, to the end of a file. A read scans the file and keeps the
last value it saw for the key. That's it. Updates are new records; deletes are records too, a
special value we'll call a *tombstone*.

![Three log segments: two sealed and read-only, and the active one that takes new writes](./images/log-segments.svg "Old segments are sealed; new writes go to the active one.")

This is slow to read, since every lookup reads everything, but writes are as fast as the disk
allows, and the file is never in a half-changed state: a record is either all there or it isn't.

## Forty lines of Go

```go
package tinydb

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type Log struct{ f *os.File }

func Open(path string) (*Log, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &Log{f: f}, nil
}

func (l *Log) Set(key, value string) error {
	_, err := fmt.Fprintf(l.f, "%s=%s\n", key, value)
	return err
}

func (l *Log) Get(key string) (string, bool, error) {
	if _, err := l.f.Seek(0, 0); err != nil {
		return "", false, err
	}
	var value string
	found := false
	sc := bufio.NewScanner(l.f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if ok && k == key {
			value, found = v, true
		}
	}
	return value, found, sc.Err()
}
```

Two things are already wrong with it, and both are on purpose. A key containing `=` breaks the
format, and `Get` gets slower with every write. [Part 2](/blog/tiny-db-indexes) fixes the second.

## What we've got

1. Writes that never overwrite anything.
2. Reads that are correct, if slow.
3. A file you can open in any editor and understand.

That last one matters more than it sounds. When something goes wrong later, being able to read
the raw data with `less` is a gift.
