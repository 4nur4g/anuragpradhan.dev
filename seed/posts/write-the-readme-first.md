---
title: Write the README first
description: >-
  Before the first line of code, write the page that explains how to use the thing. If it's hard
  to write, the design isn't done.
tags: [writing, tooling]
status: published
published_at: 2026-07-30
---

Writing the README before the code sounds backwards. It isn't: it's the cheapest prototype there
is. You find out whether the thing is easy to explain while changing your mind costs nothing.

## What goes in it

1. One sentence on what it does.
2. How to install it.
3. The smallest example that does something useful.
4. What it deliberately doesn't do.

If item 3 is long, the interface is too big. If item 4 is empty, you haven't decided yet.

## What it found, the last time

When I wrote one for [the tiny database](/blog/tiny-db-a-log-is-all-you-need), the "smallest
example" needed an `Open`, a `Set` and a `Get`, and then a `Close` I'd forgotten. The README caught
the missing `Close` before any code existed.

Some good READMEs to borrow from are those of [SQLite](https://sqlite.org/) and of
[the Go standard library packages](https://pkg.go.dev/std): short, with an example near the top.

---

A README written first also tends to be *finished*, because it was never an afterthought.
