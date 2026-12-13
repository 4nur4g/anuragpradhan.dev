---
title: "Building a tiny database, part 3: compaction"
description: An append-only log grows forever. Compaction rewrites the old parts with only the values that still matter.
tags: [databases, storage, diagrams]
status: published
published_at: 2026-07-16
---

Every `Set` in our store adds a record and nothing ever removes one. Update the same key a million
times and the log holds a million records, of which one is still true. The fix has a dull name and
a satisfying effect: **compaction**.

## Segments first

Instead of one ever-growing file, the log is a series of *segments*. When the active segment reaches
a size limit, it's sealed, never written again, and a new one is started. Sealed segments can be
rewritten at leisure, because nobody else is writing to them.

![Two old segments with overwritten values crossed out, merged into one segment holding only the latest value of each key](./images/compaction.excalidraw.svg "Compaction keeps the newest value of each key.")

## The merge

Compaction reads the sealed segments oldest first, keeps the newest value for each key, drops
tombstones, and writes the survivors to a new segment. Then, in one step, the index is pointed at
the new segment and the old ones are deleted.

```mermaid How a compaction run swaps segments
sequenceDiagram
    participant W as Writer
    participant C as Compactor
    participant I as Index
    W->>W: keeps appending to the active segment
    C->>C: merge sealed segments into a new one
    C->>I: point keys at the new segment
    C->>C: delete the old segments
```

The diagram above is a mermaid block. In the stack on your laptop it shows as code until a browser
has drawn it: open this post in the editor once, and it's drawn and stored.

## When to run it

- When the sealed segments hold, say, twice as many records as there are keys.
- Not while the disk is nearly full: the merge needs room for the new segment before the old ones go.
- Never on the active segment.

[Part 4](/blog/tiny-db-crash-recovery-and-fsync) asks the uncomfortable question this one dodged:
what happens if the power goes out halfway through?
