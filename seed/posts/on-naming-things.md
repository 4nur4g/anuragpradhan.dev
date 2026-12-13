---
title: On naming things, and the surprisingly long tail of choosing a good name for a module that nobody but you will ever read
description: Short.
tags: [writing, go]
status: published
published_at: 2026-12-08
---

A name is the only documentation most code gets. It's read far more often than it's written, so
it's worth a minute more than it usually gets.

Three tests I use:

1. **Can you say it out loud?** `usrMgrSvcImpl` fails.
2. **Does it say what, not how?** `retryQueue` beats `listOfFailedJobsWithTimestamps`.
3. **Would a newcomer guess right?** If `process()` sends email, it's named wrong.

```go
// Before
func handle(d []byte) error

// After
func saveUploadedAvatar(png []byte) error
```

This post's own title fails all three, on purpose: it's here to see how a very long title wraps
in lists and on the page.
