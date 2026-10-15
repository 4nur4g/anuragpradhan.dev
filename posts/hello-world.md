---
title: Hello, world
description: A tour of everything a post on this site can do — text, code, tables, images and more.
tags: [meta, demo]
status: published
published_at: 2026-10-06
---

This is a demo post. It exists to show every piece of formatting the site supports, so if
something here looks wrong, it will look wrong in a real post too. It was written as a markdown
file in `posts/`, uploaded by the publisher, stored in R2, and rendered to HTML by the Go API.

## Text

Paragraphs are plain markdown. You can write **bold**, *italic*, ***both***, `inline code`,
~~strikethrough~~, and [links to other pages](https://boat.dev). Bare URLs like
https://anuragpradhan.dev become links on their own.

Quotes and dashes are typeset for you: "double quotes", 'single quotes', an em dash --- like
this, and an ellipsis...

> Blockquotes get a thin rule on the left and muted text. Good for quoting someone, or for an
> aside that shouldn't interrupt the main argument.

## Lists

Unordered:

- Postgres holds metadata
- R2 holds the post body
  - and any images
  - nested lists indent like this
- The API stitches them together

Ordered:

1. Write markdown in `posts/`
2. Run the publisher
3. Refresh the page

A task list:

- [x] Design the site
- [x] Build the API and the publisher
- [ ] Write a real first post

## Code

Fenced code blocks are highlighted on the server, so no highlighting library is sent to the
browser. Colours follow the light and dark themes.

```go
// The publisher writes in dependency order: images, body, then the row.
func publish(ctx context.Context, p post) error {
	for _, img := range p.images {
		if err := bucket.Put(ctx, img.key, img.contentType, img.data); err != nil {
			return err
		}
	}
	return db.Upsert(ctx, p.row())
}
```

```ts
export async function getPost(slug: string): Promise<Post | undefined> {
  const res = await fetch(new URL(`/api/posts/${slug}`, API_URL));
  if (res.status === 404) return undefined;
  return (await res.json()) as Post;
}
```

```sql
SELECT slug, title, published_at
  FROM posts
 WHERE status = 'published' AND published_at <= now()
 ORDER BY published_at DESC;
```

```sh
cd backend
go run ./cmd/publish --env staging ../posts/hello-world.md
```

```diff
- status: draft
+ status: published
```

```yaml
title: Hello, world
tags: [meta, demo]
status: published
```

A block with no language is left plain:

```
plain text, no highlighting
```

## Tables

| Piece    | Runs on   | Ships to the reader |
|----------|-----------|--------------------:|
| Astro    | Railway   |    ~5.6 KB of JS    |
| Go API   | Railway   |             nothing |
| Postgres | Railway   |             nothing |
| R2       | Cloudflare|          the images |

## Images

Images sit next to the post and are referenced with a relative path. The publisher uploads
them, records their size so the page doesn't jump as they load, and in production they're
served from `cdn.anuragpradhan.dev`. An image on its own line with a title becomes a figure,
and the title becomes its caption.

![How a page request flows: the reader hits web, web asks the api, the api reads metadata from Postgres and the body from R2](./images/architecture.svg "One request, start to finish.")

### Smaller headings

Third-level headings exist for sub-sections. Every heading gets an anchor, shown as a `#`
when you hover it, so you can link straight to [the code section](#code).

---

## Footnotes

Footnotes collect at the bottom of the post.[^1] Each one links back to where it was cited.[^2]

[^1]: Like this one.
[^2]: Raw HTML in a post is deliberately dropped, so a post can never inject a script into the page.
