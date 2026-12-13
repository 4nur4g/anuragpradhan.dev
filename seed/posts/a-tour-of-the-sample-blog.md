---
title: A tour of this sample blog
description: Every post here is made up. This one says what the others are for, and shows the formatting a post can use.
tags: [writing]
status: published
published_at: 2026-12-01
---

Everything you're reading in this local copy of the site is **sample content**. It was written for
the repository so that anyone working on the design has realistic posts to look at: short ones and
long ones, posts in series, posts with code, tables and pictures. None of it is real writing, and
all of it is MIT-licensed like the code, so copy it, cut it up and change it as you like.

If you came here from `pnpm seed`, the posts below exist to put the site into every state it has.
The [first part of the database series](/blog/tiny-db-a-log-is-all-you-need) is the gentlest
place to start reading; the [part on crash recovery](/blog/tiny-db-crash-recovery-and-fsync) is
the long one, with a contents box.

## What each post is for

- **The database series** (four parts) has the most code, a contents rail and a contents box.
- **Terminal habits** (three parts) has shell, a `Makefile`, a long line that scrolls, and a table.
- **Drawing diagrams** (two parts) has an Excalidraw drawing, a mermaid block and a wide table.
- **Field notes** is a series with one part, so its card says "1 part".
- One post has [a very long title](/blog/on-naming-things), to see how titles wrap.
- In the editor you'll also see a draft and a post scheduled for 2030.

## Text

Paragraphs are plain markdown with **bold**, *italic*, `inline code`, ~~strikethrough~~ and
[a link to another site](https://example.com). Quotes and dashes are typeset: "like this" --- and
an ellipsis...

> A blockquote is for a passage worth setting apart. It can run over several lines, and the
> second paragraph of a quote keeps the same rule beside it.
>
> --- someone, somewhere

Footnotes collect at the bottom.[^1]

## Code, briefly

```diff
- const timeout = 30;
+ const timeout = 30_000; // milliseconds, not seconds
```

```sql
SELECT slug, title FROM posts WHERE status = 'published' ORDER BY published_at DESC LIMIT 6;
```

![A small round icon, smaller than the column, to show an image that isn't stretched](./images/tiny-icon.png)

---

That's the tour. The rest is in the posts themselves.

[^1]: Like this one. A footnote links back to where it was cited.
