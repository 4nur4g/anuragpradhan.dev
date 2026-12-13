---
title: When a diagram should be a table
description: If every box has the same five properties, you're drawing a table badly.
tags: [diagrams, writing]
status: published
published_at: 2026-11-19
---

A diagram is good at relationships. It's bad at attributes. The moment each box carries a list of
properties, the reader stops following arrows and starts comparing, and comparing is what tables
are for.

Here's a comparison that started life as a diagram of five boxes, each with a little list inside:

| Store          | Kind        | Keeps data on restart | Typical latency | Good for                          | Watch out for                  |
|----------------|-------------|:---------------------:|----------------:|-----------------------------------|--------------------------------|
| In-process map | memory      | no                    | ~100 ns         | caches you can rebuild            | memory growth                  |
| Redis-like     | memory + log| optional              | ~0.2 ms         | sessions, counters, queues        | eviction surprises             |
| SQLite         | file        | yes                   | ~0.05 ms        | one machine, many reads           | one writer at a time           |
| Postgres       | server      | yes                   | ~1 ms           | almost everything                 | connection limits              |
| Object storage | service     | yes                   | ~20–100 ms      | big files, backups, static assets | listing is slow and eventual   |

On a narrow screen the table scrolls sideways rather than squeezing its columns, which is the right
trade: a table you can scroll is still a table.

## A rule of thumb

- Arrows between things → a diagram.
- The same questions asked of each thing → a table.
- Both → a diagram for the shape, then a table for the details, as in
  [the first part](/blog/boxes-and-arrows-a-field-guide).
