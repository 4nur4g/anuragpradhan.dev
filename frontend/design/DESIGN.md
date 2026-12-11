# anuragpradhan.dev — design spec

Derived from [`boat-dev-design-notes.md`](./boat-dev-design-notes.md). The live implementation is
[`../src/styles/global.css`](../src/styles/global.css), which started as a port of
[`mockups/style.css`](./mockups/style.css). When this document and `global.css` disagree, the
CSS wins and this document should be corrected. The mockups are kept as the original reference.

**Principle:** the design should read as *documentation written by someone with taste*, not as a
landing page. Content first, chrome quiet, nothing decorative that isn't also useful, with two
deliberate exceptions that give the site its identity: **one accent colour** (oxblood), used
for the site's own voice (links, labels, the wordmark, corner marks), and the page as a
**drafting sheet on a mat**: a solid reading column laid on a plain, slightly deeper paper. Both are
fixed; don't add a second accent or a second decoration.

---

## 1. Tokens

All colour lives in CSS custom properties on `:root`, with `.dark` on `<html>` swapping the
palette. No component ever hardcodes a hex value.

```css
:root {
  --bg: #f4f2ec;           /* the mat */
  --bg-elevated: #fffefb;  /* the sheet: the reading column */
  --fg: #111111;  --fg-heading: #111111;
  --fg-muted: #5f5c56;  --fg-faint: #6b6760;
  --accent: #9f1239;  --link: var(--accent);  --link-hover: #881337;
  --hairline: #d6d1c4;  --surface: #efece4;  --selection: #fecdd3;
  --rule: color-mix(in srgb, var(--hairline) 85%, transparent);
  --corner: var(--accent);
}

.dark {
  --bg: #0f1012;  --bg-elevated: #17181b;
  --fg: #cdcbcb;  --fg-heading: #f2f1f1;
  --fg-muted: #94929a;  --fg-faint: #8b8990;
  --accent: #fb7185;  --link-hover: #fda4af;
  --hairline: #30333a;  --surface: #1d1f23;  --selection: #4c0519;
}
```

Warm paper tones in light, near-black slate in dark. Text sits on the sheet (`--bg-elevated`)
or, in code blocks and a hovered list row, on `--surface`, its darkest ground; `--fg-faint` is
the lightest grey that still passes WCAG AA (4.5:1) on `--surface`, because it carries real
information: dates, reading time, labels, tags. Dark headings are a soft `#f2f1f1` rather than
pure white, next to `#cdcbcb` body text.

**The accent** (`--accent`, oxblood `#9f1239`; rose `#fb7185` in dark, where the deep red would
be too dim to read) is the only colour on the page. It marks: links and their hover, the
wordmark's `.dev`, section labels and the archive's months, Start here's numerals and the series cards' counts, the article's
date line, the `§` before each prose h2, the blockquote rule, the corner marks, the intro's
contour map, the focus ring and (as a tint) text selection. Body text, headings, dates in
lists and the nav stay neutral.

A `.matrix` theme (`--bg: #060f09`, `--fg: #c2ffd2`, accent `#30ff7a`) exists in boat.dev's
dashboard and would drop straight into this token structure. **Not in scope** — noted only
because the architecture makes it a fifteen-line addition later.

### Theme resolution

1. Inline `<script>` in `<head>` — before any paint — reads `localStorage.theme`, falls back to
   `matchMedia('(prefers-color-scheme: dark)')`, and adds `.dark` to `<html>`. This prevents the
   white flash; it must stay inline and synchronous.
2. A toggle in the header writes the choice to `localStorage` and flips the class. The same
   script keeps `<meta name="theme-color">` in step with the mat (`#f4f2ec` / `#0f1012`), so phone browser
   chrome follows the toggle rather than the OS.
3. Button label names the *destination* theme ("dark" when light is active), not the current one.

## 2. Typography

| Role | Family | Size | Weight | Tracking |
|---|---|---|---|---|
| Intro title (h1, home and /about) | Newsreader | 44px (34px mobile) / 1.05 | 500 | −0.02em |
| Article and page title (h1) | Newsreader | 38px (30px mobile; resume 44 / 34px) / 1.1 | 500 | −0.01em |
| Section head (prose h2) | Newsreader, after an accent `§` | 24px (22px mobile) | 600 | −0.01em |
| Subsection (prose h3) | Newsreader | 21px | 600 | −0.01em |
| Start here titles / numerals | Newsreader | 20px / 24px accent (numerals 22px mobile) | 500 | −0.01em / 0 |
| Series-card titles | Newsreader | 20px / 1.3 | 500 | −0.01em |
| Post-list and post-nav titles | Newsreader | 19px / 17px | 500 | −0.01em |
| Archive titles (All writing) | Inter | 15px / 1.45 | 400 | −0.005em |
| Standfirst | Newsreader italic | 20px (19px mobile) / 1.45 | 400 | 0 |
| Body, prose included | Inter | **16px / 1.65 on every screen** | 400 | 0 |
| Summaries (Start here / series cards) | Inter | 14.5px / 14px, 1.5 | 400 | 0 |
| Code blocks | mono | 13px / 1.6 | 400 | 0 |
| Dates, article meta, counts | mono | 13px | 400 | 0.02em |
| Nav, footer | mono | 12–13px | 400–500 | 0.02em |
| Eyebrow labels ("START HERE", months) | mono, in `--accent` | 12px, uppercase | 400 | 0.08em |

**Size type by x-height, not by px.** What the eye reads as size is the height of the
lowercase letters, and it differs a lot between faces: Inter's x-height is about 0.55 of its
size, Newsreader's about 0.44, most text faces' about 0.5. So Inter 16px (x 8.7px) already
reads like 17–18px of most faces: it's the median of 13 engineering blogs measured with canvas
`measureText('x')` (8.6px), where Inter 18px (9.8px) was larger than all but two. Compare the
measured x-height, not the font-size, whenever two faces sit together: an 18px Newsreader h3
(x 8.0) would look *smaller* than 16px Inter body, so h3 is 21px (x 9.3) and h2 24px (x 10.7);
the Start here and series-card titles (20px serif, x 8.9) stay above the archive's 15px Inter
(x 8.2); the 20px italic standfirst (x 9.0) sits just above the body.

Line length at 16px in the 592px column: a median of 75 characters a line (measured), inside
Butterick's 45–90. On a 390px phone it's a median of 41, a little under 45; the alternative is
body text under 16px, which USWDS rules out for running text.

Display type is a text serif, Newsreader, for every title; everything you read at length is
Inter, and everything that is data (dates, labels, nav) is monospace. Labels never go serif.

**Weights are capped at 400/500/600.** Nothing heavier — that cap is most of what makes the
boat.dev aesthetic legible rather than shouty. (One exception, not ours to set: the generated
syntax theme, `code.css`, bolds some tokens, which Geist Mono 700 draws.)

Fonts are self-hosted by Astro's Fonts API (`astro.config.mjs`), each with metric-matched
fallbacks so the swap doesn't move the page:

| Face | Source | File | Loaded |
|---|---|---|---|
| Inter 400–600 upright (variable) | Google | 47 KB | preloaded, every page |
| Newsreader 500 upright | Fontsource (static) | 23 KB | preloaded, every page |
| Newsreader 600 upright | Fontsource (static) | 23 KB | on use: prose h2/h3, below the title |
| Newsreader 400 italic | Fontsource (static) | 24 KB | on use: the standfirst (posts, series, tags) |
| Geist Mono 400, 500 | our subset (static) | 8 KB each | preloaded, every page: dates, labels, the wordmark (500), code |
| Geist Mono 700 | our subset (static) | 8 KB | on use: the syntax theme's bold |
| Inter 400, 500, 600 (static) | Fontsource | ~23 KB each | `/resume` only, for print; preloaded only for the PDF printer |

Four preloaded files, **86 KB** (70 KB before Geist Mono). A post page fetches ~133 KB of fonts. Newsreader comes from Fontsource because it serves each weight as its own
small file; Google sends one ~58 KB variable file for 500 and 600 together (~130 KB with the
optical-size axis), which would all be preloaded. Inter stays **upright only**
(`styles: ["normal"]`; its italics were ~150 KB of preloads for rare `<em>`, which gets a
synthesized slant).

**Monospace is Geist Mono** (Vercel, OFL), the same face on every system; it was the system
stack, so SF Mono on a Mac, Consolas on Windows and Liberation or DejaVu Mono on Linux and in
the production PDF. It's the closest to SF Mono, which is what the design was approved in: the
same 0.6 em advance (the archive's columns, labels and code lines measure the same to 0.5px),
and an x-height of 0.53 em against Inter's 0.55. The files are our own subset of the official
release (`src/assets/fonts/geist-mono/`, README there), because Fontsource's and Google's latin
subsets leave out the arrows the mono links use ("all series →", "← home"). Geist Mono has no
ligatures, and code sets `font-variant-ligatures: none` anyway, so `-->` always shows as typed.
Its fallback while it loads is Courier New with metric overrides: no layout shift from the swap.

**resume.pdf.** The printed resume sets its body in Inter, its name and section heads in
Newsreader 600, and its dates and labels in Geist Mono. Its Inter is a second, static copy:
Chrome's PDF writer can't subset a variable font, so the screen's variable Inter would go into
the PDF as unnamed Type 3 glyph drawings (which is what happened up to December 2026, along with
the old display face for the name — a `/BaseFont` listing shows neither, only the system fallbacks).
Static files embed as named TrueType subsets: `Inter-Regular`, `Inter-SemiBold`,
`Newsreader…-SemiBold`, `GeistMono-Regular`, `GeistMono-Medium`. `@media print` rules don't fetch their fonts on screen, so Base.astro
preloads these faces when the printer asks (`?print=`). One thing stays a system font: "→" in
body text, which no Inter subset covers (Arial on a Mac, DejaVu Sans on Cloudflare).

Links are underlined with 1px thickness at 3px offset, never colour-only. The underline rests at
35% of the link colour and goes solid on hover, so links are findable without shouting.

Headings use `text-wrap: balance` and paragraphs `text-wrap: pretty`, which avoids lopsided titles
and single orphaned words. Keyboard focus shows a 2px ring in `--link` (the accent) with a 3px offset.

## 3. Layout

- Single centred column, `max-width: 640px`, `padding: 0 24px`. That's 592px of text, about 75
  characters a line (median) at the 16px article size, the comfortable reading range. At 720px, lines ran
  to about 89 characters.
- **The sheet on the mat.** The body's own background is a solid stripe of `--bg-elevated`
  exactly the column's width, over the plain mat, `--bg` (`global.css`, `body`). No extra
  element or positioned layer: it's two background layers. No shadow under the sheet. The
  sheet reads by its tone, its edges and their corner marks; nothing is drawn on the mat.
  (The mat was first a faint 20px dot grid. It was replaced by the plain mat because the dots
  competed with the text: beside the column, and behind the contents rail, they read as
  texture under the words.)
  Below 640px the stripe is the whole screen, so phones see only the sheet. In print it's plain
  white.
- The column's outer edges are drawn as 1px `--rule` lines, running the
  full height of the page (`body::before`) and crossing the header and footer rules, so the
  column reads as a sheet of paper with a 24px margin inside. Zone rules (below) reach out 24px to
  meet them; their content doesn't move. Where a zone rule, or the header's or footer's, meets a
  column edge it carries a corner mark: a tick in `--corner` (the accent) running 8px along the edge each way and 8px in along the rule, like
  the corner protectors on a mounted print. Every arm is a 1px hairline in the full accent,
  drawn on the very pixel of the line it marks, so it's centred by construction and crisp at
  1x and 2x; the marks paint over the edges and rules, never under them. (Earlier marks were
  3px strokes, which read as blots; a translucent accent was tried to lighten them and turned
  pink on the cream, so the weight came down instead and the length went up.) From 721px the body is an even
  number of pixels wide (`round(down, 100%, 2px)`), so the centred column, its edges and its
  marks start on a whole pixel at any window width. Edges and marks are hidden below 720px, where they'd sit on the screen's edges, and in print.
- **One meaning per rule.** Each kind of line says one thing, on every public page:

  | Rule | Means | Where |
  |---|---|---|
  | Page-wide, `--rule` | the page's chrome | the header's bottom and the footer's top, only |
  | Sheet-wide, `--rule`, corner marks | a new zone | between homepage sections (Start here, Series, All writing); between About's sections; the intro card's bottom; one rule above a post's end zone (series, Related, older/newer, foot); the foot of the series, tag and index pages; a prose `hr` |
  | Text-width, `--rule-row` (`--hairline` at 70%), no marks | the next row of a list | Start here, Related, series and tag page lists, the indexes, archive months (never straight under a section label), About's timeline entries, the resume's entries |
  | Box, `--rule` | a thing you click or fill in | series cards, form controls, buttons |
  | Nothing | — | between a page's title block and its body (the Contents box included) |

- **A mark copies its junction.** It shows exactly how the lines meet there: a **plus** where
  a rule crosses a column edge (arms out onto the mat as well as into the sheet, and up and
  down the edge), a **T pointing in** where a rule stops at the edge, a **T pointing down**
  where a divider starts at a rule and runs down only. Every junction, from 721px:

  | Junction | Pages | Mark |
  |---|---|---|
  | Header's bottom rule × both column edges | every public page | plus |
  | Admin bar's bottom rule × both column edges | every page, for the admin | plus |
  | Footer's top rule × both column edges | every public page | plus |
  | Intro card's bottom rule × both edges | home, About | T in |
  | Section rules (`.section ~ .section`) × both edges | home (Series, All writing), About | T in |
  | The end-of-post rule (`.article-end`) × both edges | posts | T in |
  | Older/newer and foot rules outside an end zone × both edges | series, tag and index pages | T in |
  | Prose `hr`, the footnotes' `hr` × both edges | posts | T in |
  | Admin post table, each row's rule × both edges | /admin | T in |
  | Editor bar's rule × the split between writing and preview | post editor, preview on, ≥1101px | T down |

  The post and resume editors are full-width workspaces (Base's `workspace` prop): paper edge
  to edge, no mat, no column edges, so their bar's rule has no marks except the split's. The
  admin pages inside the column (tags, series, Start here) have no rule that reaches an edge.
  Text-width row rules never meet an edge and carry no marks.
- **One mark where two would tangle.** Two marked rules closer than 24px read as one knotted
  double mark, so only one keeps its marks: a page-wide plus over a zone rule's T, and the
  sticky header's plus over everything (`lib/marks.ts`, its choice tested; the others fade out
  in 150ms). In a static layout no two marked rules come that close: every zone has room
  above and below its rule (checked on every public page, all 35 posts and the admin pages at
  721, 900, 1180 and 1440px). The near pairs all come from the sticky header, as rules scroll
  up under it:

  | Near pair | When | Keeps its marks |
  |---|---|---|
  | Header's plus × the end-of-post rule's T | at the end of a post, scrolled to the bottom, when the window's height rests the end zone's rule just under the header (11px at 944px tall on a 1440px window) | header |
  | Header's plus × any zone rule's T (intro card, sections, `hr`, older/newer and foot) | while it scrolls under the header | header |
  | Header's plus × the admin bar's plus | while the admin bar scrolls under the header | header |
  | Header's plus × an admin table row's T | while the row scrolls under the header | header |

  The footer's plus can't reach the header's (the page ends first), and the editor split's
  T is the only mark in its workspace.

  Inside a zone, space separates the parts, not more rules. Prose keeps its own figures: code
  blocks, tables and blockquotes are drawn as before. The admin pages keep their tables' rules.
- `border-radius: 0` everywhere. No exceptions in this design.
- **No shadows at all.** Separation is done with 1px rules in `--rule`: `--hairline` at 85%, so every
  line on the page (rules, borders, the column's edges) is drawn at the same weight, clear enough
  that the page's structure registers. In print `--rule` is `--hairline` at full strength.
- Vertical rhythm: 56px header, **56px (`--page-top`) above every page's first line** (48px on phones;
  the same on all pages, so nothing jumps during client-side navigation), 40px between a page's
  sections, 96px before the footer.
- The homepage: with 37 posts, five series and Start here it's about 3,800px on a desktop.
  Start here uses a 64px first column (52px on phones) instead of 104px, since its numerals
  are short, and titles then rarely wrap.
- The body is a flex column, so on short pages the footer stays at the bottom of the window.

## 4. Components

**Header** — 56px tall, hairline bottom border, sticky: over the column it's the solid sheet, so
text scrolls away under it; either side it's the mat at 88% with a 6px blur (the column's edges run through it), and `scroll-padding-top` keeps `#heading`
links from landing underneath. Wordmark `anuragpradhan.dev` in mono at left
(the `.dev` in `--accent`, hidden below 360px so everything fits on a 320px phone); `about`
(→ `/about`), `resume` (→ `/resume`) and the theme toggle at right; the current page's link
carries `aria-current="page"` and reads in `--fg`. `/about` also links the resume, beside its PDF. There's no separate post index: the homepage lists
every post (see **Homepage**). The toggle is a 16px half-filled circle in the nav's colour, with
no box, in a 40px hit area; it turns over (180°, 320ms) when the theme flips, and stays still
under reduced motion. Nav links get vertical padding for ~40px tap targets. The toggle's
`aria-label`/`title` name the theme it switches *to*.

**Intro card** (`.intro-card`) — opens both the homepage and `/about`, in the same spot, so
moving between them keeps the page's shape. Not a box: a band across the full column, edge to
edge, ruled below only (the header's rule is the one above it), with its text on the page's
margin like everything else; the h1 sits `--page-top` under the header like every page's
first line (there used to be an empty, ruled 56px band above it). An h1 (44px Newsreader), the bio, and a row of links along the bottom
(`.intro-card-foot`), with no rule above it: it belongs to the intro. On `/about` the h1 is "About" and the row is `→ resume` and the PDF
button. Its rule carries corner marks at the column's edges, like every other break (see Layout).

In the card's top-right corner, starting at the header's rule, a small topographic map
(`.intro-map`, `src/lib/intro-map.ts`) fades out of the edge: hairline contours in the accent
(26%/50% alpha in light, 20%/40% in dark) around a hill just off the corner, every fifth line a
shade darker as on a survey map, slowly changing. It's the site's one piece of motion, kept to
one spot. A 300×190 canvas (200×126 on phones) at 30fps that stops off screen or in a hidden tab;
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
2. **Start here**: a numbered index, still one `<ol>` of ordinary rows (not cards: the posts
   are alike, and a list scans faster, per NN/g). Large numerals `01`… in 24px accent
   Newsreader in the first column (hidden from screen readers, which hear the list's own
   numbers), a 20px title, and the description in 14.5px muted Inter clamped to two lines,
   rather than cut mid-word on one;
3. **Series**: cards, two columns (one at 640px and below), since a series is a collection to
   browse rather than one more post. Each card is one link: a 20px Newsreader title (an h3), the
   description in 14px muted Inter clamped to three lines, and the length as text, "9 parts",
   13px accent mono, pinned to the card's foot. Nothing drawn per part, so a long series takes
   no more room than a short one. 1px `--rule` border, no radius; on hover the border turns
   `--accent`, the card fills with `--surface` and the title turns accent (120ms, none under
   reduced motion); keyboard focus gets the site's ring. "all series →" in the section head;
4. **All writing**: a quiet archive. Posts are grouped by month on the server
   (`byMonth` in `src/lib/reader.ts`): each month is a row, ruled (`--rule-row`) above all but the first, its label (an h3, 12px
   accent mono: "Dec", or "Dec 2025" for any year but the current one) in an 88px left column,
   then each post as a two-digit day ("08", 13px faint mono, tabular) and the title in 15px
   Inter, not the serif: these are an index to scan, not headlines. No rules between posts;
   the title turns accent on hover. At 640px and below the month sits above its posts. With
   nothing curated above it, its heading is visually hidden and it sits right under the intro;
5. "Browse by tag:" in 13px faint mono, then each tag's label linking to `/tags/<slug>`, most
   used first, in the muted link style of `.links`.

**Section head** — flex row: a 12px uppercase mono label at left (an `<h2>`, for the page outline), an optional "all posts →" at
right. No rule underneath: a title belongs to what follows it, and a rule would cut it off. (The
same goes for the resume's section labels on screen; the printed resume keeps them.)

**Post list item** — a two-column grid, 104px date column plus flexible title column, 14px vertical
padding, a row rule (`--rule-row`, as wide as the text) between items and none after the last: rules separate, they don't close. Date is 13px mono in `--fg-faint` with tabular numerals; title is
19px/500 Newsreader in `--fg-heading`; a 14px muted excerpt sits underneath. The same row lists series,
parts and tags, with "4 posts" or "Part 2" (`.aside`, styled as the date) in the first column. The whole row is the link. On hover the
title turns `--accent`, and a row with an excerpt also fills with `--surface` out to the
column's edges (120ms; no transition under reduced motion). The archive's index rows only
change colour. Below 600px the grid collapses to a single stacked column.

**Article** — date · reading time in 13px mono, in the accent, *above* the title (there's no genre label).
A post in a series has a second mono line under it, "Part 2 of 4 · <series>", linking to the
series. Then the h1, and the description as a **standfirst**: Newsreader italic, 20px (19px on
phones), 1.45, `--fg-muted`. Then **Contents**, in one of two places by width. As a rail
(from 1180px) it sits in the empty margin and costs the reader nothing, so any post with 3+
sections (h2s and h3s) has one. As a box at the top (below 1180px) it pushes the article down,
so only a long post earns it: 1,200+ words and 4+ sections. The list is rendered once; a post
with the rail but not the box marks it `rail-only`, hidden below 1180px, so nothing above the
article moves (`showContents` and `showContentsRail` in `lib/reader.ts`). The box: a `<details>`,
closed, unruled (it's part of the title block), its summary the 12px label with `+`/`−`, opening to the h2s and h3s
(h3s indented 18px) as 15px muted links. From **1180px** the same list, rendered once, is a
**rail** on the mat right of the sheet: fixed, 40px clear of the sheet (640 + 2 × (40 + 200) =
1120px, so ~30px is left to the window's edge), its top clearing the 56px sticky header by
`--page-top`; the script opens it. 13px Inter in `--fg-faint` on a 1px hairline, h3s indented;
the section being read (the last heading above a line 30% down the window, found by an
IntersectionObserver) is in the accent with `aria-current="true"`, and marked by one 3px bar on the track (`aria-hidden`), centred on it (a pixel either side of
the track's own; without the script, the item's own 3px border, on the same pixels), that slides to it and takes its height: transform only, 280ms
with a slight overshoot that settles (`--ease-magnet`; moves over 72px take the gentler
`--ease-magnet-far`, so a long jump never visibly bounces); the text's colour crossfades in
150ms. A click on an item smooth-scrolls to its heading (focus moves there too) and holds the
bar on it until the scroll ends (`scrollend`, or a quiet 150ms where unsupported), so it never
steps through the sections passed. Reduced motion: the bar jumps and the scroll is instant.
The logic is `src/lib/contents-rail.ts`, its arithmetic tested. No
"% read": that would need a scroll handler. Hidden in print. Headings jump to 88px from the top
(`scroll-margin-top`), clear of the header. Then `.prose`. Tags in the article footer, next to
"← home", are labels from the tag list linking to `/tags/<slug>`, in the foot's quiet link
style (no underline until hover), so they don't look like buttons; a tag that isn't on the
list stays plain text. Series and tag pages use the same head: a mono line ("Series · 4
parts", "Tag · 7 posts", the first word linking to the index), the h1, the standfirst.

**Heading anchors** — the renderer shifts headings so a post's shallowest is an h2 (posts are
mostly written with `###`), then appends a `#` link to every h2/h3. Faint mono, 0.75em,
invisible until the heading is hovered or the link focused (always shown on touch). Headings
carry `scroll-margin-top: 32px` so a `#link` doesn't land them on the window edge.

**Prose** — 16px/1.65 on every screen, `> * + *` margin of 22px. Inline code is a quiet `--surface` tint with no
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
the lazy image loads. Blockquotes are a 2px accent rule on the left with muted text, no italics, no quote marks.
Each prose h2 opens with an accent `§` (hidden from screen readers).
Tables are borderless except for hairline row separators, with mono uppercase headers.

**Lists** use @tailwindcss/typography's proportions. Items are 8px apart against 22px between
paragraphs, so a list reads as one unit. A lead-in line ("Steps:") sits 12px above its list.
Markers are lighter than the text: faint small squares for bullets, faint en dashes when
nested, and faint monospace numerals for ordered lists. Native markers are styled via
`::marker` rather than hidden, because Safari drops list semantics for screen readers when they're
removed. **Task lists** use a drawn 14px square checkbox with a hairline border and no radius.
Checked boxes are filled with `--fg`, and completed items turn `--fg-muted`.

**End of a post** — one zone (`.article-end`) under one sheet-wide rule with corner marks,
40px below it: the series box, Related, the post nav and the foot, separated by 48px of space,
not rules.

**Series box** — first in the end zone for a post in a series, unboxed. "PART 2 OF 4" label and the series title (a link),
then the previous and next parts in the post nav's two columns ("← Part 1", "Part 3 →").

**Related** — after the series box: a "Related" section head and three ordinary post-list
rows (date, title, excerpt): the posts sharing the most tags with this one, newest first among
equals, never the post's own series, filled with the newest posts when few share a tag.

**Post nav** — above the article foot when there are other posts: two columns, `← Older` left
and `Newer →` right as 12px mono labels over the post title (17px/500 Newsreader). Stacks
under 600px.

**Article foot** — "← home" left in 12px mono, the post's tags right. Wraps on narrow screens. On
series, tag and index pages, where it's the end zone on its own, it has the zone rule above.

**Footer** — hairline top, 12px mono, copyright left, `rss` and `github` right. Stacks on mobile.
The links are 40px-tall tap targets (padding, cancelled by negative margins, so nothing moves).

## 5. Pages

| Route | Content |
|---|---|
| `/` | Hero (name, one-line bio, links), Start here, Series, every post by month, Browse by tag (§4, Homepage). |
| `/blog/[slug]` | Full article: meta row, series line, title, standfirst, Contents, prose body, series box, Related, post nav, article foot. |
| `/series`, `/series/[slug]` | Every series (count, title, description); one series: its numbered parts with descriptions. |
| `/tags`, `/tags/[slug]` | Every tag on a live post, most used first, with counts; one tag: label, description, its posts. |
| 404 | "Not found", links home, to series and to tags, and the five newest posts. |
| `/about` | Intro card: h1 "About", two paragraphs of bio (second in `--fg-muted`), then `→ resume` and the PDF button along the bottom. Below it a "Highlights" section: three one-line achievements as a plain bulleted list (faint markers), each linking to the post that tells it. Then a "Journey" section: a muted intro line, then a timeline rendered from `src/lib/journey.ts`, newest first: roles, projects, education and milestones, each a short paragraph in the reader's voice rather than resume bullets. Same grid as the post list (104px `when` column, then a kind label, title, text, optional `→` links), with a row rule between entries, none above the first or after the last. `/journey`, its old address, redirects here. An entry marked `draft: true` shows (dimmed) only in `pnpm dev`. |
| `/resume` | Web resume rendered from `src/lib/resume.ts`: education, experience, projects, skills, in one column. Its print styles give a light, one-page A4 layout: header across the top, experience left, everything else right. `pnpm resume:pdf` prints that to `public/resume.pdf` (committed), which the "resume.pdf" button downloads. A role marked `draft: true` in `resume.ts` shows only in `pnpm dev`, never in a build or the PDF. |
| `/rss.xml`, `/sitemap.xml`, `/robots.txt` | Generated, not designed. The feed is full text. |

## 6. Metadata and SEO

Every page emits `<title>`, `<meta name="description">`, and a canonical URL. Post pages
additionally emit OpenGraph (`og:type=article`, title, description, published time) and
`twitter:card` tags.

Every page has a 1200×630 share card (`og:image`, `twitter:card=summary_large_image`).
Chat apps show the card at about half size with the page's title, description and domain
printed beneath it, so the card carries only what reads at that size and isn't repeated there.
Drawn in Go (`backend/internal/og`) as the site's light theme, from its `:root` tokens (named
in `og.go`): the plain mat (`--bg`, nothing drawn on it, as on the site; the card's 20px dot
grid went with the site's), and on it a sheet (`--bg-elevated`) inset 36px, edged with a 1px
`--rule`, with an oxblood cross on each corner: 2px thick, reaching 16px past the edge each way.
That's the site's 1px, 8px-arm mark at twice the size, since chat apps show the card at about
half. It stays at 2px rather than the site's 1px because cards are also shown smaller: shrunk
to 400px wide, a 1px arm fades to a pale pink and the corners all but vanish, while 2px still
reads as a near-full accent line on a white or dark chat background. The mat's band keeps the card distinct on a white chat background. The favicon's `a.`
sits top left in Geist Mono SemiBold, sheet-coloured on an 88px `--accent` tile (8.0:1). The
title is `--fg-heading` (18.7:1 on the sheet), in Newsreader SemiBold at the largest of 112/96/80/68px it fits (2 lines at 112 and 96, 3 below,
then "…"), and for posts a footer with the date and reading time in Inter 36px, `--fg-muted` (6.6:1).
(Cards were dark from 29 November to December 2026, because the first white card had small type and
an empty middle; the large title and footer fixed that, and they stay.)
The title uses Newsreader's display cut (opsz 72), which the site doesn't serve: it's embedded
in the Go binary, so it costs readers nothing, and it's drawn for sizes like these. Every title
on the site fits whole at 80px or more (`TestRealTitlesFitWhole`). Fonts, their sources and
licences: `backend/internal/og/fonts/` and the comments in `og.go`.
The description stays off the card. Posts' cards are uploaded content-hashed beside their
images and returned by the API as `og_image`; after changing `internal/og`, redraw them with
`go run ./cmd/publish --env production --redraw-cards`. Other pages use
`src/assets/og-default.png` (just the name), written by
`go run ./cmd/ogdefault ../frontend/src/assets/og-default.png`; it's imported, so its URL
carries a content hash and apps that cache cards by URL fetch the new one. `apple-touch-icon.png` (180px)
covers iOS, which ignores SVG favicons. **This is the reason the site server-renders** — a client-rendered SPA
cannot produce correct per-post tags for crawlers and link unfurlers.

## 7. Accessibility and performance targets

- Contrast on the sheet (`--bg-elevated`), light / dark: body 18.7 / 11.0; `--fg-muted` 6.5 / 5.8;
  `--fg-faint` 5.6 / 5.1; accent (links, labels, meta) 7.9 / 6.6. On `--surface`, the darkest
  ground text sits on: `--fg-faint` 4.8 / 4.8, accent 6.8 / 6.1. On the mat (only the header's
  edges; no text sits there today): accent 7.2 / 7.1. Every text token passes WCAG AA on every
  ground. Verify any new token before adding it.
- The theme toggle carries `aria-label`; the current nav item carries `aria-current="page"`.
- Focus states use the browser default outline — do not remove it.
- **JavaScript budget: the theme script, the small site script (toggle, nav state, copy
  buttons, link previews), the contents rail (`lib/contents-rail.ts`, bundled), the marks that give way to a nearer one (`lib/marks.ts`, bundled), and Astro's `<ClientRouter />`.** No UI framework runtime ships to the reader;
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
- Transitions are a short crossfade on `<main>` only (120ms; see Motion). Header and footer get `transition:persist`
  so they never re-render. Respect `prefers-reduced-motion` (no animation, instant swap).
- **Theme must survive the swap.** The inline theme script also listens for `astro:after-swap`
  and re-applies `.dark` before paint, otherwise dark mode flashes to light on every navigation.
  The click handler is delegated on `document` and bound once; per-page work (toggle label,
  `aria-current`, copy buttons) runs on first load and again on `astro:after-swap`, because
  `astro:page-load` did not fire on the initial load in Astro 7.3 during testing.
- External links and the RSS link are full navigations, as they should be.

## Motion

Motion is for **feedback, a change of state, or navigation**, never decoration (NN/g,
"The role of animation and motion in UX"). Durations follow NN/g's "Executing UX animations":
100–150ms for hover and small feedback, 200–300ms for things entering or moving, exits shorter
than entrances; and the more often a motion is seen, the shorter and subtler it is. Only
`transform` and `opacity` animate, except colours, underlines, and a disclosure's height.

**Tokens** (`global.css`, `:root`; script reads them through `lib/motion.ts`):

| Token | Value | For |
|---|---|---|
| `--dur-press` | 100ms | a button held down |
| `--dur-1` | 120ms | hover and small feedback: colour, underline, the copy button |
| `--dur-exit` | 150ms | things leaving; text crossfades |
| `--dur-2` | 220ms | things entering or opening; the theme crossfade |
| `--dur-move` | 280ms | the contents indicator travelling |
| `--ease-out` | `cubic-bezier(.2, 0, 0, 1)` | entrances and most transitions |
| `--ease-in` | `cubic-bezier(.4, 0, 1, 1)` | exits |
| `--ease-magnet` | `cubic-bezier(.34, 1.36, .64, 1)` | the indicator's settle, moves up to 72px |
| `--ease-magnet-far` | `cubic-bezier(.34, 1.2, .64, 1)` | the indicator's settle, longer moves |

**What moves:**

- **Links:** on hover the underline darkens and draws in towards the text (offset 3px → 2px),
  120ms. The nav and the wordmark, which have no underline at rest, fade one in as it rises
  (6px → 3px).
- **Start here rows:** the title takes the accent and a small `→` slides in 4px beside it, 150ms.
  Archive rows change colour only.
- **Series cards:** the border darkens and the four corner marks fade in at the card's corners,
  150ms. No lift, no shadow.
- **Contents rail:** one indicator slides to the section being read and settles (§4, Contents).
- **Theme toggle:** the page crossfades between palettes in 220ms with
  `document.startViewTransition`, element transitions held meanwhile; instant where view
  transitions don't exist. Nothing else moves; the icon turns over without spinning.
- **Navigation:** the 120ms crossfade of `<main>` (§8). A shared-element morph of a post's
  title from its list row to the article heading was tried and dropped: the row's 15px
  one-line title and the 38px heading on three or four lines wrap differently, and mid-morph
  both showed, ghosted and stretched, at 1440 and 390. A post also appears more than once on
  some pages (Start here and All writing), and duplicate transition names cancel the whole
  transition.
- **Disclosures:** the contents box (below 1180px) and admin's tag rows open by their height
  in 220ms and close in 150ms (`interpolate-size: allow-keywords`, `::details-content`);
  instant where unsupported.
- **Admin:** toasts and notices enter with a 220ms fade and a 4px rise and toasts leave in
  150ms; the editors' save status crossfades as it changes ("saving…", "saved",
  "unpublished changes"); buttons give a pixel while pressed (100ms). A button that's working
  pulses (it is waiting, and says so in its label).
- **Copy button:** "copied" fades in, and out again before "copy" returns.

**Rejected**, because they delay reading and pull the eye from the text: scroll-triggered
entrances or fade-ins of content, parallax, corner marks that animate on scroll, looping or
auto-playing motion, and staggered entrances on page load.

**Reduced motion** (`prefers-reduced-motion: reduce`) is one switch at the end of
`global.css`: every transition and animation, admin's included, runs in 0.01ms (so
`transitionend` still fires), loops stop, scrolling is instant, and view transitions don't run.
`::details-content` has its own rule, and script motion (the indicator's smooth scroll,
`lib/motion.ts`) checks the query itself.

## Link previews

Hovering a link in running text (mouse only) shows a small card after 400ms: a mono
label (the path, or the site's name), the title, and up to three lines of
description. Square, hairline border, `--bg-elevated`, text only: no images
from other sites. It sits under the link, flips above near the bottom of the
screen, and stays inside the text column. Only links in running text get one:
a post's `.prose`, and paragraphs marked `data-previews` (the About page's
intro and journey text). Cards, lists, nav, headers, footers and the contents
never do; they already say where they go. Nor do downloads, files, footnotes,
heading anchors or in-page `#` links. `data-no-preview` still opts a part of
the text out.

Pages on this site are previewed from their own `<meta>` tags. Other sites go
through `/link-preview?url=…` (`src/lib/link-preview.ts`), which fetches only
public https addresses and returns text.
