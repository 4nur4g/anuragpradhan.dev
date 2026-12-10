# anuragpradhan.dev — design spec

Derived from [`boat-dev-design-notes.md`](./boat-dev-design-notes.md). The live implementation is
[`../src/styles/global.css`](../src/styles/global.css), which started as a port of
[`mockups/style.css`](./mockups/style.css). When this document and `global.css` disagree, the
CSS wins and this document should be corrected. The mockups are kept as the original reference.

**Principle:** the design should read as *documentation written by someone with taste*, not as a
landing page. Content first, chrome nearly invisible, nothing decorative that isn't also useful.

---

## 1. Tokens

All colour lives in CSS custom properties on `:root`, with `.dark` on `<html>` swapping the
palette. No component ever hardcodes a hex value.

```css
:root {
  --bg: #ffffff;  --bg-elevated: #ffffff;
  --fg: #111111;  --fg-heading: #111111;
  --fg-muted: #6b6b6b;  --fg-faint: #767676;
  --link: #2563eb;  --link-hover: #1e40af;
  --accent: #5ac8fa;
  --hairline: #e0e0e0;  --surface: #f7f7f7;  --selection: #dcebfc;
}

.dark {
  --bg: #141415;  --bg-elevated: #1a1a1c;
  --fg: #cdcbcb;  --fg-heading: #f2f1f1;
  --fg-muted: #8f8d93;  --fg-faint: #85838a;
  --link: #7fb0ff;  --link-hover: #a8caff;
  --accent: #5ac8fa;
  --hairline: #2e2e31;  --surface: #212125;  --selection: #1f3350;
}
```

`--fg-faint` is the lightest grey that still passes WCAG AA (4.5:1) on each background,
because it carries real information: dates, reading time, labels, tags. The dark `--surface`
and `--hairline` sit a step above `--bg` so inline code and code blocks read as surfaces.
Dark headings are a soft `#f2f1f1` rather than pure white, next to `#cdcbcb` body text.

Light values come straight from boat.dev's marketing CSS; dark values from its dashboard's
`.dark` theme, with links lightened to stay legible on `#141415`.

A `.matrix` theme (`--bg: #060f09`, `--fg: #c2ffd2`, accent `#30ff7a`) exists in boat.dev's
dashboard and would drop straight into this token structure. **Not in scope** — noted only
because the architecture makes it a fifteen-line addition later.

### Theme resolution

1. Inline `<script>` in `<head>` — before any paint — reads `localStorage.theme`, falls back to
   `matchMedia('(prefers-color-scheme: dark)')`, and adds `.dark` to `<html>`. This prevents the
   white flash; it must stay inline and synchronous.
2. A toggle in the header writes the choice to `localStorage` and flips the class. The same
   script keeps `<meta name="theme-color">` in step (`#ffffff` / `#141415`), so phone browser
   chrome follows the toggle rather than the OS.
3. Button label names the *destination* theme ("dark" when light is active), not the current one.

## 2. Typography

| Role | Family | Size | Weight | Tracking |
|---|---|---|---|---|
| Page title (h1) | Funnel Display | 40px (32px mobile) | 600 | −0.02em |
| Article title | Funnel Display | 36px (27px mobile) | 600 | −0.02em |
| Section head (h2) | Funnel Display | 22px | 600 | −0.02em |
| Subsection (h3) | Funnel Display | 17px | 600 | −0.02em |
| Body | Inter | 16px / 1.65; **17px / 1.7 in articles** | 400 | 0 |
| Metadata, nav, footer | mono | 12–13px | 400–500 | 0.02em |
| Eyebrow labels | mono | 11px, uppercase | 400 | 0.08em |

**Weights are capped at 400/500/600.** Nothing heavier — that cap is most of what makes the
boat.dev aesthetic legible rather than shouty.

Fonts are self-hosted by Astro's Fonts API: `Funnel Display` 500/600 and `Inter` 400/500/600,
**upright only** (`styles: ["normal"]`; the italics were ~150 KB of preloads for rare `<em>`,
which now gets a synthesized slant). Five preloaded files, ~180 KB. Monospace is the system
stack — no webfont, no download.

Links are underlined with 1px thickness at 3px offset, never colour-only. The underline rests at
35% of the link colour and goes solid on hover, so links are findable without shouting.

Headings use `text-wrap: balance` and paragraphs `text-wrap: pretty`, which avoids lopsided titles
and single orphaned words. Keyboard focus shows a 1.5px ring in `--link` with a 3px offset.

## 3. Layout

- Single centred column, `max-width: 640px`, `padding: 0 24px`. That's 592px of text, about 70–75
  characters a line at the 17px article size, the comfortable reading range. At 720px, lines ran
  to about 89 characters.
- The column's outer edges are drawn as 1px `--rule` lines, running the
  full height of the page (`body::before`) and crossing the header and footer rules, so the
  column reads as a sheet of paper with a 24px margin inside. The rules across the column (list
  rows, `hr`, the post and article foot) reach out 24px to meet them; their content doesn't move.
  Every break, wherever a rule meets a column edge (header, footer, the intro's rules, list rows,
  `hr`), carries a corner mark: a 1.5px tick in `--corner` (`--hairline` at 50%, a
  touch above the rules) running 5px along the edge each way and 5px in along the rule, like
  the corner protectors on a mounted print. Edges and marks are hidden below 720px, where they'd sit on the screen's edges, and in print.
- `border-radius: 0` everywhere. No exceptions in this design.
- **No shadows at all.** Separation is done with 1px rules in `--rule`: `--hairline` at 40%, so every
  line on the page (rules, borders, the column's edges) is drawn at the same faint weight. In print
  `--rule` is `--hairline` at full strength.
- Vertical rhythm: 56px header, **56px above every page title** (48px on phones; the same on all pages, so nothing
  jumps during client-side navigation), 40px between a page's sections, 96px before the footer.
- The homepage stays short: with 35 posts and everything curated it's under ~2,500px on a
  desktop. Its lists use a 64px first column (52px on phones) instead of 104px, since what sits
  there ("Nov 27", "01", "4 posts") is short, and titles then rarely wrap.
- The body is a flex column, so on short pages the footer stays at the bottom of the window.

## 4. Components

**Header** — 56px tall, hairline bottom border, sticky: it stays at the top on `--bg` while the page
scrolls under it (the column's edges run through it), and `scroll-padding-top` keeps `#heading`
links from landing underneath. Wordmark `anuragpradhan.dev` in mono at left
(the `.dev` in `--fg-faint`, hidden below 360px so everything fits on a 320px phone); `about`
(→ `/about`), `resume` (→ `/resume`) and the theme toggle at right; the current page's link
carries `aria-current="page"` and reads in `--fg`. `/about` also links the resume, beside its PDF. There's no separate post index: the homepage lists
every post (see **Homepage**). The toggle is a 16px half-filled circle in the nav's colour, with
no box, in a 40px hit area; it turns over (180°, 320ms) when the theme flips, and stays still
under reduced motion. Nav links get vertical padding for ~40px tap targets. The toggle's
`aria-label`/`title` name the theme it switches *to*.

**Intro card** (`.intro-card`) — opens both the homepage and `/about`, in the same spot, so
moving between them keeps the page's shape. Not a box: a band ruled above and below across the
full column, edge to edge, with its text on the page's margin like everything else; an h1
(32px), the bio, and a row of links along the bottom
(`.intro-card-foot`), with no rule above it: it belongs to the intro. On `/about` the h1 is "About" and the row is `→ resume` and the PDF
button. Its rules carry corner marks at the column's edges, like every other break (see Layout).

In the card's top-right corner, a small topographic map (`.intro-map`, `src/lib/intro-map.ts`)
fades out of the edge: hairline contours around a hill just off the corner, every fifth line a
shade darker as on a survey map, slowly changing. It's the site's one piece of motion, kept to
one spot. A 240×150 canvas (180×112 on phones) at 30fps that stops off screen or in a hidden tab;
one still frame under reduced motion; hidden in print.

**Hero** — the homepage's intro card: h1 name, one line of bio (the longer version is on `/about`), and along the bottom,
a row of contact icons (`src/components/ContactIcon.astro`): Tabler's outline email, GitHub,
LinkedIn and X marks at 16px with a 1px stroke, in `--fg-muted`, named for screen readers by
`aria-label`. Each sits in a 40×40 tap target made of padding, with negative margins so the icons
stay 18px apart and the row looks the same. `/resume` keeps the same links as mono words, because the PDF needs the URLs
written out. No arrows in a row of links: four arrows read
as bullets. A faint `→` is kept for a *standalone* link (`→ resume`, `→ github`), where only the
word is underlined, never the arrow.

**Homepage** — top to bottom, each part hidden when it has nothing to show:
1. the intro card;
2. **Start here**: the curated posts in order, numbered `01`… in the first column, each a title
   and a one-line description (cut with an ellipsis);
3. **Series**: one row each, "n posts" in the first column, the title and a one-line
   description, linking to `/series/<slug>`; "all series →" in the section head;
4. **All writing**: every post under its year (the 11px mono label), each row a short date
   ("Nov 27") and the title, no excerpt. Set close like an index (2px padding, 5px on phones)
   with no rules or corner marks between rows. With nothing curated above it, its heading is
   visually hidden and the list sits right under the intro, as it always has;
5. "Browse by tag:" in 13px faint mono, then each tag's label linking to `/tags/<slug>`, most
   used first, in the muted link style of `.links`.

**Section head** — flex row: an 11px uppercase mono label at left (an `<h2>`, for the page outline), an optional "all posts →" at
right. No rule underneath: a title belongs to what follows it, and a rule would cut it off. (The
same goes for the resume's section labels on screen; the printed resume keeps them.)

**Post list item** — a two-column grid, 104px date column plus flexible title column, 14px vertical
padding, a rule between items and none after the last: rules separate, they don't close. Date is 12px mono in `--fg-faint` with tabular numerals; title is
17px/500 in `--fg-heading`; a 14px muted excerpt sits underneath. The same row lists series,
parts and tags, with "4 posts" or "Part 2" (`.aside`, styled as the date) in the first column. The whole row is the link; only
the title underlines on hover. Below 600px the grid collapses to a single stacked column.

**Article** — date · reading time in 12px faint mono *above* the title (there's no genre label).
A post in a series has a second mono line under it, "Part 2 of 4 · <series>", linking to the
series. Then the h1, and the description as a **standfirst**: 19px (17px on phones), 1.5,
`--fg-muted`. A long post (1,200+ words and 4+ sections) then has **Contents**: a `<details>`,
closed, between hairlines, its summary the 11px label with `+`/`−`, opening to the h2s and h3s
(h3s indented 18px) as 15px muted links. Then `.prose`. Tags in the article footer, next to
"← home", are labels from the tag list linking to `/tags/<slug>`, in the foot's quiet link
style (no underline until hover), so they don't look like buttons; a tag that isn't on the
list stays plain text. Series and tag pages use the same head: a mono line ("Series · 4
parts", "Tag · 7 posts", the first word linking to the index), the h1, the standfirst.

**Heading anchors** — the renderer shifts headings so a post's shallowest is an h2 (posts are
mostly written with `###`), then appends a `#` link to every h2/h3. Faint mono, 0.75em,
invisible until the heading is hovered or the link focused (always shown on touch). Headings
carry `scroll-margin-top: 32px` so a `#link` doesn't land them on the window edge.

**Prose** — 17px/1.7, `> * + *` margin of 22px. Inline code is a quiet `--surface` tint with no
border, at 0.85em, and keeps its padding when it wraps (`box-decoration-break: clone`). Tables sit
in a `.table-wrap` the renderer adds, so wide tables scroll inside it on phones instead of moving the
whole page; headers don't wrap. Code blocks are framed by the renderer:
`.code-block` (hairline border, `--surface`) holds a 32px `.code-head` (hairline under it, the
language in 11px faint mono, `text` when none) and the `<pre>` (13px, `overflow-x: auto`, no
radius). The header stays put while long lines scroll. The site script adds a `copy` button
to the header: faint mono, shown on block hover/focus, always on touch, "copied" for 1.5s.
Under 600px, `<pre>` fades its right 28px edge so it reads as scrollable, and tabs are 2 wide.
Inline code is the `--surface` tint at 0.85em with `1px 4px` padding, tight enough that
following punctuation doesn't float away.

**Figures** — an image alone in its paragraph with a markdown title (`![alt](x.png "Caption")`)
renders as `<figure>` with the title as a 12px faint mono `<figcaption>`. Every local image
carries `width`/`height` (measured by the publisher), so the page reserves its space before
the lazy image loads. Blockquotes are a left hairline with muted text, no italics, no quote marks.
Tables are borderless except for hairline row separators, with mono uppercase headers.

**Lists** use @tailwindcss/typography's proportions. Items are 8px apart against 22px between
paragraphs, so a list reads as one unit. A lead-in line ("Steps:") sits 12px above its list.
Markers are lighter than the text: faint small squares for bullets, faint en dashes when
nested, and faint monospace numerals for ordered lists. Native markers are styled via
`::marker` rather than hidden, because Safari drops list semantics for screen readers when they're
removed. **Task lists** use a drawn 14px square checkbox with a hairline border and no radius.
Checked boxes are filled with `--fg`, and completed items turn `--fg-muted`.

**Series box** — after the prose of a post in a series: the one boxed thing on the page, a
1px `--rule` border, no radius, no shadow. "PART 2 OF 4" label and the series title (a link),
then the previous and next parts in the post nav's two columns ("← Part 1", "Part 3 →").

**Related** — after the series box: a "Related" section head and three ordinary post-list
rows (date, title, excerpt): the posts sharing the most tags with this one, newest first among
equals, never the post's own series, filled with the newest posts when few share a tag.

**Post nav** — above the article foot when there are other posts: two columns, `← Older` left
and `Newer →` right as 11px mono labels over the post title (15px/500), hairline top. Stacks
under 600px.

**Article foot** — hairline top rule, "← home" left in 12px mono, the post's tags right. Wraps on narrow screens.

**Footer** — hairline top, 12px mono, copyright left, `rss` and `github` right. Stacks on mobile.
The links are 40px-tall tap targets (padding, cancelled by negative margins, so nothing moves).

## 5. Pages

| Route | Content |
|---|---|
| `/` | Hero (name, one-line bio, links), Start here, Series, every post by year, Browse by tag (§4, Homepage). |
| `/blog/[slug]` | Full article: meta row, series line, title, standfirst, Contents, prose body, series box, Related, post nav, article foot. |
| `/series`, `/series/[slug]` | Every series (count, title, description); one series: its numbered parts with descriptions. |
| `/tags`, `/tags/[slug]` | Every tag on a live post, most used first, with counts; one tag: label, description, its posts. |
| 404 | "Not found", links home, to series and to tags, and the five newest posts. |
| `/about` | Intro card: h1 "About", two paragraphs of bio (second in `--fg-muted`), then `→ resume` and the PDF button along the bottom. Below it a "Highlights" section: three one-line achievements as a plain bulleted list (faint markers), each linking to the post that tells it. Then a "Journey" section: a muted intro line, then a timeline rendered from `src/lib/journey.ts`, newest first: roles, projects, education and milestones, each a short paragraph in the reader's voice rather than resume bullets. Same grid as the post list (104px `when` column, then a kind label, title, text, optional `→` links), with a rule above the first entry and between entries, none after the last. `/journey`, its old address, redirects here. An entry marked `draft: true` shows (dimmed) only in `pnpm dev`. |
| `/resume` | Web resume rendered from `src/lib/resume.ts`: education, experience, projects, skills, in one column. Its print styles give a light, one-page A4 layout: header across the top, experience left, everything else right. `pnpm resume:pdf` prints that to `public/resume.pdf` (committed), which the "resume.pdf" button downloads. A role marked `draft: true` in `resume.ts` shows only in `pnpm dev`, never in a build or the PDF. |
| `/rss.xml`, `/sitemap.xml`, `/robots.txt` | Generated, not designed. The feed is full text. |

## 6. Metadata and SEO

Every page emits `<title>`, `<meta name="description">`, and a canonical URL. Post pages
additionally emit OpenGraph (`og:type=article`, title, description, published time) and
`twitter:card` tags.

Every page has a 1200×630 share card (`og:image`, `twitter:card=summary_large_image`).
Chat apps show the card at about half size with the page's title, description and domain
printed beneath it, so the card carries only what reads at that size and isn't repeated there.
Drawn in Go (`backend/internal/og`) on the dark-theme `--bg`: the favicon's `a.` tile top left,
the title in Funnel Display at the largest of 112/96/80/68px it fits (2 lines at 112 and 96, 3 below,
then "…"), and for posts a footer with the date and reading time in Inter 36px, `--fg-muted`.
The description stays off the card. Posts' cards are uploaded content-hashed beside their
images and returned by the API as `og_image`; after changing `internal/og`, redraw them with
`go run ./cmd/publish --env production --redraw-cards`. Other pages use
`src/assets/og-default.png` (just the name), written by
`go run ./cmd/ogdefault ../frontend/src/assets/og-default.png`; it's imported, so its URL
carries a content hash and apps that cache cards by URL fetch the new one. `apple-touch-icon.png` (180px)
covers iOS, which ignores SVG favicons. **This is the reason the site server-renders** — a client-rendered SPA
cannot produce correct per-post tags for crawlers and link unfurlers.

## 7. Accessibility and performance targets

- Contrast against `--bg`: body 18.9:1 (light) / 11.4:1 (dark); `--fg-muted` 5.3 / 5.6;
  `--fg-faint` 4.5 / 4.9; links 5.2 / 8.4. Every text token passes WCAG AA. Verify any new
  token before adding it.
- The theme toggle carries `aria-label`; the current nav item carries `aria-current="page"`.
- Focus states use the browser default outline — do not remove it.
- **JavaScript budget: the theme script, the small site script (toggle, nav state, copy
  buttons), and Astro's `<ClientRouter />`.** No UI framework runtime ships to the reader;
  markdown is rendered to HTML on the server. The site script runs on load and after every
  swap; each step is idempotent.
- Target: Lighthouse 100 across the board, and a post page under 50 KB excluding webfonts.

## 8. Navigation

In-site navigation must **not** feel like a page reload — no white flash, no scroll jump, no
header/footer re-paint.

- `<ClientRouter />` (from `astro:transitions`) in the base layout intercepts internal link
  clicks, fetches the next page's HTML, and swaps the DOM in place — SPA feel, while every URL
  is still a real server-rendered page (direct visits, crawlers, and no-JS readers get full HTML).
- **Prefetch on hover/focus** (`prefetch: { defaultStrategy: 'hover' }` in `astro.config`), so the
  next page is usually in memory before the click lands.
- Transitions are a short crossfade on `<main>` only. Header and footer get `transition:persist`
  so they never re-render. Respect `prefers-reduced-motion` (no animation, instant swap).
- **Theme must survive the swap.** The inline theme script also listens for `astro:after-swap`
  and re-applies `.dark` before paint, otherwise dark mode flashes to light on every navigation.
  The click handler is delegated on `document` and bound once; per-page work (toggle label,
  `aria-current`, copy buttons) runs on first load and again on `astro:after-swap`, because
  `astro:page-load` did not fire on the initial load in Astro 7.3 during testing.
- External links and the RSS link are full navigations, as they should be.

## Link previews

Hovering a link in the text (mouse only) shows a small card after 400ms: a mono
label (the path, or the site's name), the title, and up to three lines of
description. Square, hairline border, `--bg-elevated`, text only: no images
from other sites. It sits under the link, flips above near the bottom of the
screen, and stays inside the text column. Not shown for the nav, the post list
(it already shows titles and summaries), the contact links, downloads, or
in-page `#` links. Add `data-no-preview` to an element to opt its links out.

Pages on this site are previewed from their own `<meta>` tags. Other sites go
through `/link-preview?url=…` (`src/lib/link-preview.ts`), which fetches only
public https addresses and returns text.
