---
title: "Boxes and arrows: a field guide"
description: Most diagrams are boxes joined by arrows. A few habits make the difference between one people read and one they skip.
tags: [diagrams, writing]
status: published
published_at: 2026-11-05
---

A diagram earns its place when it shows something prose can't: shape. Which things talk to which,
what comes first, where the data ends up. Here are the habits that make one readable.

## Draw fewer boxes

Every box is a thing the reader has to hold in mind. If two boxes always move together, they're
one box. This drawing has four, and that's about the most a reader takes in at a glance:

![A request goes from you to the server, which tries the cache first and then the database](./images/request-flow.excalidraw.svg "A hand-drawn sketch: the server tries the cache, then the database.")

The sketchy style isn't decoration. It tells the reader "this is the idea, not the exact
architecture", which is usually what a post wants to say.

## Number the arrows

If order matters, say so on the arrow: "1. try here", "2. then here". A reader shouldn't have to
guess which way to read a picture.

## Let a tool lay it out

For a sequence or a flow, a text-based diagram is often better than a drawing, because it's
easy to change. This one is mermaid:

```mermaid The same request, as a flowchart
flowchart LR
    you[You] --> server[The server]
    server -->|1. try| cache[(Cache)]
    server -->|2. on a miss| db[(Database)]
```

Locally it shows as code until it's drawn: open the post in the editor once. [Part 2](/blog/when-a-diagram-should-be-a-table)
is about when not to draw at all.
