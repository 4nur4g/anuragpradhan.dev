# anuragpradhan.dev — design spec

Derived from [`boat-dev-design-notes.md`](./boat-dev-design-notes.md). The live implementation is
[`../src/styles/global.css`](../src/styles/global.css), which started as a port of
[`mockups/style.css`](./mockups/style.css). When this document and `global.css` disagree, the
CSS wins and this document should be corrected. The mockups are kept as the original reference.

**Principle:** the design should read as *documentation written by someone with taste*, not as a
landing page. Content first, chrome quiet, nothing decorative that isn't also useful, with one
deliberate exception that gives the site its identity: **one accent colour** (a royal-blue
fountain-pen ink), used for the site's own voice (links, labels, the wordmark). The text is
blue-black ink on one plain white paper. Space keeps its parts apart; a hairline appears only
to enclose a discrete thing (a code block, a card, a button), never to divide rows or
sections (see **Space, not rules**, §3). Don't add a second accent, and don't add decoration
to the borders.

---

## 1. Tokens

All colour lives in CSS custom properties on `:root`, with `.dark` on `<html>` swapping the
palette. No component ever hardcodes a hex value.

```css
:root {
  --bg: #ffffff;           /* the paper: the page, and anything laid on it */
  --fg: #1d2433;  --fg-heading: #14213d;   /* blue-black ink */
  --fg-muted: #565a63;  --fg-faint: #5f6169;
  --accent: #1f3fb4;  --link: var(--accent);  --link-hover: #16308c;
  --hairline: #d9dbe1;  --surface: #f1f2f5;  --selection: #cfdcff;
  --rule: color-mix(in srgb, var(--hairline) 85%, transparent);
  --control: #80848f;      /* a form field's border: 3.7:1 */
  --scrollbar: #d9dbe1;  --scrollbar-hover: #a6a9b3;
}

.dark {
  --bg: #121620;
  --fg: #cfd3dc;  --fg-heading: #eef1f7;
  --fg-muted: #9297a3;  --fg-faint: #898e9a;
  --accent: #8eaaff;  --link-hover: #b3c6ff;
  --hairline: #2b3242;  --surface: #1a1f2b;  --selection: #22315f;
  --control: #636977;      /* 3.3:1 */
  --scrollbar: #2b3242;  --scrollbar-hover: #4a5263;
}
```

**One background.** The page is one paper, `--bg`, edge to edge: no mat round the column, no
column edges. (Until December 2026 the column was a lighter sheet, `#fffefb`, on a deeper mat,
`#f4f2ec`, with 1px edges; the two tones were 1.11:1 apart in light and 1.07:1 in dark, too
close to read as two surfaces, and 21 of 24 comparable personal sites use one background. The
sheet's tone became the paper; `--bg-elevated` was retired rather than kept as an alias, and
everything that sat on it now sits on `--bg` and keeps itself apart by a border, `--surface`
or its existing shadow.) `--control` is the one border that has to be found, not just seen: a
form field's (WCAG 1.4.11, 3:1); `--hairline` measures 1.4:1 and stays for decoration.

Blue-black ink on white paper in light; in dark, a blue-black night (`#121620`) with
cool pale-grey text. The page is written, not printed: the body text is a blue-black ink
(`#1d2433`, headings a shade deeper, `#14213d`) rather than a neutral black, so it sits in the
same family as the accent without becoming a second colour, and the paper is plain white, with
no cream tint and no grain. (Until December 2026 the paper was a warm off-white, `#fffefb`, with
warm greys and an oxblood accent, `#9f1239`, rose `#fb7185` in dark; the owner moved the site to
blue ink from browser mock-ups.) The greys (`--fg-muted`, `--fg-faint`, `--hairline`,
`--surface`) are cool to match, in both themes. Text sits on the paper (`--bg`)
or, in code blocks and a hovered list row, on `--surface`, its darkest ground; `--fg-faint` is
the lightest grey that still passes WCAG AA (4.5:1) on `--surface`, because it carries real
information: dates, reading time, labels, tags. Dark headings are a soft `#eef1f7` rather than
pure white, next to `#cfd3dc` body text.

**The accent** (`--accent`, a royal-blue fountain-pen ink, `#1f3fb4`; a paler `#8eaaff` in
dark, where the deep blue would be too dim to read) is the only colour on the page. Blue ink is
the colour of a hand-written correction or note in the margin, and of a link, so the one
colour on the page still means "the writer's own voice, and something to follow". It marks:
links and their hover, the
wordmark's `.dev`, section labels and the archive's months, Start here's numerals and the series cards' counts, the article's
date line, the `§` before each prose h2, the blockquote rule, the series cards' hover, the intro's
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
   script keeps `<meta name="theme-color">` in step with the paper (`#ffffff` / `#121620`), so phone browser
   chrome follows the toggle rather than the OS.
3. Button label names the *destination* theme ("dark" when light is active), not the current one.

## 2. Typography

| Role | Family | Size | Weight | Tracking |
|---|---|---|---|---|
| Intro title (h1, home and /about) | Newsreader | 44px (34px mobile) / 1.05 | 500 | −0.02em |
| Article and page title (h1) | Newsreader | 38px (27px mobile; resume 44 / 34px) / 1.1 | 500 | −0.01em |
| Section head (prose h2) | Newsreader, after an accent `§` | 24px (22px mobile) | 600 | −0.01em |
| Subsection (prose h3) | Newsreader | 21px | 600 | −0.01em |
| Start here titles / numerals | Newsreader | 20px / 24px accent (numerals 22px mobile) | 500 | −0.01em / 0 |
| Series-card titles | Newsreader | 20px / 1.3 | 500 | −0.01em |
| Post-list and post-nav titles | Newsreader | 19px / 17px | 500 | −0.01em |
| Archive titles (All writing) | Inter | 15px / 1.45 | 400 | −0.005em |
| Standfirst | Newsreader italic | 20px (17px mobile) / 1.45 | 400 | 0 |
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

On phones (below 600px) the title block shrinks and the body doesn't: the post h1 drops to
27px and the standfirst to 17px (x 7.7), while the body stays at 16px. At 19px on a 390px
phone the italic standfirst ran larger than the body and took about a third of the first
screen before the post began. The body keeps its 16px because readability research (Rello et
al., CHI 2016) favours larger, not smaller, body text.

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

**resume.pdf.** The printed resume is the screen resume on paper, in the light theme's
colours whatever theme the screen shows: blue-black ink on white, section labels, the
wordmark's `.dev` and the links (clickable in the PDF) in the ink-blue accent. Like the
screen it draws no rules: the masthead, the section heads and the entries are set apart by
space alone (until December 2026 the masthead and each section head were ruled below). It
keeps the screen's type roles at 10pt: the name in Newsreader 500, section heads as uppercase
Geist Mono labels in the accent, the body in Inter, and dates and labels in Geist Mono. In black-and-white printing the
accent comes out a dark grey (about 9.9:1), so nothing depends on it being blue. (Until
December 2026 it kept a separate grey look, with `#2563eb` links and Newsreader 600 section
heads.) Its Inter is a second, static copy:
Chrome's PDF writer can't subset a variable font, so the screen's variable Inter would go into
the PDF as unnamed Type 3 glyph drawings (which is what happened up to December 2026, along with
the old display face for the name — a `/BaseFont` listing shows neither, only the system fallbacks).
Static files embed as named TrueType subsets: `Inter-Regular`, `Inter-SemiBold`,
`Newsreader…-Medium`, `GeistMono-Regular`, `GeistMono-Medium`. `@media print` rules don't fetch their fonts on screen, so Base.astro
preloads these faces when the printer asks (`?print=`). One thing stays a system font: "→" in
body text, which no Inter subset covers (Arial on a Mac, DejaVu Sans on Cloudflare).

Links are underlined with 1px thickness at 3px offset, never colour-only; in running text
(`.prose`) the underline is 1.5px, a pen's line rather than a hairline. The underline rests at
35% of the link colour and goes solid on hover, so links are findable without shouting.

Headings use `text-wrap: balance` and paragraphs `text-wrap: pretty`, which avoids lopsided titles
and single orphaned words. Keyboard focus shows a 2px ring in `--link` (the accent) with a 3px offset.

## 3. Layout

- Single centred column, `max-width: 640px` (`--measure-read`), `padding: 0 24px`. That's 592px of text, about 75
  characters a line (median) at the 16px article size, the comfortable reading range. At 720px, lines ran
  to about 89 characters.
- **Two widths: one for reading, one for browsing.** Every page is that 640px column except the
  homepage from 1180px, whose column is `--measure-home`, **1120px**, as newspapers set a front
  page wider than an article. A post stays at 640: its lines are inside the 50–75 character
  optimum (and WCAG 1.4.8's 80), its right margin holds the contents rail, and posts have no
  footnotes for a margin column to hold. The homepage is an index to browse, and at 640 it ran
  to 3,729px at 1440 (4.1 screens); at 1120 it's 2,393px (2.7). 1120 is the span a post takes
  with its rail (640 + 2 × (40 + 200)), so it fits from the same breakpoint, leaving ~30px of
  margin each side at 1180, 80px at 1280 and 160px at 1440. One source of truth: Base's `wide`
  prop puts `wide` on `<body>`, and `body.wide` sets `--measure`, so the column and the
  header's and footer's content follow it. Below 1180px `body.wide` changes nothing.
- **One paper, no edges.** `html` and `body` are both `--bg`, and nothing is drawn beside the
  column: no stripe, no edge lines, no shadow. The column is found by its text. (The page was first a sheet on a mat, the mat first a faint 20px
  dot grid and then plain; see **One background**, §1, for why both went.) In print it's plain
  white.
- **No corner marks.** (Until December 2026 every rule's end carried an
  8px oxblood plus, like a registration mark on a print, with a script, `lib/marks.ts`, that
  dropped the marks of a rule that came within 24px of another. They were there to mark the
  column's edges on a mat; with the mat and the edges gone, they were removed too.) From 721px
  the body is an even number of pixels wide (`round(down, 100%, 2px)`), so the centred column
  starts on a whole pixel at any window width: its vertical hairlines (the series cards'
  sides) land on one pixel rather than blurring across two.
- **Space, not rules.** Nothing on the public pages divides one row or section from the
  next with a line. Proximity does it: rows are kept apart by their padding, zones by about
  twice the space between their rows. Two findings decided it (December 2026).
  Row dividers don't measurably help scanning: in Enders' test (A List Apart, 2008) lined
  rows performed no better than plain ones, and zebra stripes only slightly. And an
  enclosure, a common region (Palmer 1992), is one of the strongest grouping cues there is,
  so it is kept for what it says: *this is one thing*. Until December 2026 the site drew
  four kinds of rule (page-wide under the header and over the footer, column-wide between
  zones, text-width between rows, and boxes); the first three went. At first the space
  each one sat in stayed, and the page read loose: a gap with a line in it reads as two
  gaps either side of a thing, the same gap empty as one band. So the bands were closed up
  until the space between groups is about twice the space inside them (Refactoring UI's
  "avoid ambiguous spacing"), and no more.

  | Line | Means | Where |
  |---|---|---|
  | Box, `--rule` | one discrete thing | code blocks (and the code head's underline), series cards, the PDF button, the link preview, the diagram viewer's bar and controls |
  | Box, `--control` | a thing you fill in | form fields |
  | Row line, `--rule` | a table's row | prose tables (`th`, `td`): a table is a grid, and its lines are its structure |
  | Edge, `--rule` | content is passing under the header | the header's foot, only once the page has scrolled |
  | Nothing | — | everything else: between rows, between sections, the intro's foot, the end of a post, the footer, a prose `hr` (space alone), the contents rail (its marker stands alone) |

  The spaces that carry the structure: 72px between zones (homepage sections, About's
  sections: 32px of margin and the section's 40px of padding), about twice the space
  between rows; 64px under the intro (its foot's 24px and the section's 40px); 88px from a
  post's body to its end zone, then 48px between the parts inside it; 48px from a list to
  the foot that ends an index page; 40px between timeline and resume entries, 64px between
  resume sections; 28px between archive months; 72px before the footer (48px of margin and
  its 24px of padding). The admin pages keep their tables' and panels'
  rules (`admin.css`).

- `border-radius: 0` everywhere. No exceptions in this design.
- **No shadows, but two.** Separation is done with space; the borders that enclose things
  are 1px in `--rule` (`--hairline` at 85%), so every line on the page is drawn at the same
  weight. The only shadows are on things that float over text: the link preview,
  and in the admin the toast and the publish panel. In print `--rule` is `--hairline` at full strength.
- Vertical rhythm: 56px header, **56px (`--page-top`) above every page's first line** (48px on phones;
  the same on all pages, so nothing jumps during client-side navigation), 72px between a page's
  zones, 72px before the footer.
- The homepage: with 36 posts, five series, Start here and the tags it's 3,729px below 1180px
  and 2,393px from 1180px (see **Homepage**, wide).
  Start here uses a 64px first column (52px on phones) instead of 104px, since its numerals
  are short, and titles then rarely wrap.
- The body is a flex column, so on short pages the footer stays at the bottom of the window.

## 4. Components

**Header** — 56px tall, sticky: solid paper (`--bg`) across the window, so text scrolls away
under it and nothing shows through (it was the mat at 88% with a 6px blur either side of the
column, and the solid sheet over it). At the top of the page it has no edge: it sits on the
paper like the rest. Once the page has scrolled by a pixel, content is passing under it, so a
1px `--rule` hairline appears along its foot (`.site-header::after`), else text would vanish
into an edgeless band. It's driven by a CSS scroll timeline (`animation-timeline: scroll(root)`,
a 0–1px range and `steps(1, jump-end)`), so no script; the line is on or off, never faded,
which leaves reduced motion nothing to remove. A browser without scroll timelines (Firefox,
for now) shows no line at all. The animation is written in longhands, because the build's
minifier otherwise folds the timeline into the `animation` shorthand, which can't carry one,
and Chrome then drops the declaration. And `scroll-padding-top` keeps `#heading`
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
edge, with no rule at either end (space ends it: 64px to the next section's label), with its
text on the page's margin like everything else; the h1 sits `--page-top` under the header like every page's
first line (there used to be an empty, ruled 56px band above it). An h1 (44px Newsreader), the bio, and a row of links along the bottom
(`.intro-card-foot`), with no rule above it: it belongs to the intro. On `/about` the h1 is "About" and the row is `→ resume` and the PDF
button.

In the card's top-right corner, starting at the header's foot, a small topographic map
(`.intro-map`, `src/lib/intro-map.ts`) fades out of the corner. Its top edge fades into the
paper too, over 48px (a second, linear mask intersected with the radial one), since no rule
under the header cuts it off any more and a cut would read as a hard edge; on the wide
homepage, where its right side ends mid-page, that side fades the same way. The map: hairline contours in the accent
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
   rather than cut mid-word on one (on the wide homepage, a lead and a list: below);
3. **Series**: cards, two columns (one at 640px and below, three on the wide homepage), since a series is a collection to
   browse rather than one more post. Each card is one link: a 20px Newsreader title (an h3), the
   description in 14px muted Inter clamped to three lines, and the length as text, "9 parts",
   13px accent mono, pinned to the card's foot. Nothing drawn per part, so a long series takes
   no more room than a short one. 1px `--rule` border, no radius; on hover the border and the
   title turn `--accent` (120ms, instant under reduced motion), as a link's text does: the
   whole card is one link, and colour is how the site shows a link. Colour only: no fill, lift
   or shadow. (Until December 2026 the border darkened and an 8px oxblood corner faded in at
   each of the card's corners, the corner marks' language; they went with the marks.)
   Keyboard focus gets the site's ring. "all series →" in the section head;
4. **All writing**: a quiet archive. Posts are grouped by month on the server
   (`byMonth` in `src/lib/reader.ts`): each month is a row, 28px from the next, its label (an h3, 12px
   accent mono: "Dec", or "Dec 2025" for any year but the current one) in an 88px left column,
   then each post as a two-digit day ("08", 13px faint mono, tabular) and the title in 15px
   Inter, not the serif: these are an index to scan, not headlines. No rules;
   the title turns accent on hover. At 640px and below the month sits above its posts. With
   nothing curated above it, its heading is visually hidden and it sits under the intro, its
   first month 64px below it, as a headed section's label would be;
5. "Browse by tag:" in 13px faint mono, then each tag's label linking to `/tags/<slug>`, most
   used first, in the muted link style of `.links`.

**Homepage, wide** (from 1180px; `body.wide`, `global.css`): the column is 1120px and the parts
are laid out in full-width rows for browsing. One rule decides it: **only blocks of about the
same height share a row; everything else spans the column.** (A first version paired Start here
with Series and left the intro alone across the column; both left empty bands, the intro's text
ending 60% across and Start here 320px short of Series.) Each row is a zone, spaced as below
1180px; inside a row, less space separates the parts.
1. **The intro and Latest.** The intro keeps a post's column (592px of text, its 62ch
   measure, the map in its corner, its top and right edges fading into the paper). Beside
   it, two gutters (48px) away and with no divider, the **Latest** panel: the
   newest post a reader can see (`latestPost`, `lib/reader.ts`) as a 24px Newsreader link with
   its date and reading time in 13px faint mono, then **Topics**: the six most used tags with
   posts (`topTopics`), in the muted link style, and "all topics →" to `/tags` when there are
   more. Six, not eight: two lines, so Latest ends 47px below the intro's icons instead of
   72px (eight took a third line). The newest post was ~1,270px down, in the archive; NN/g
   finds 57% of viewing time above the fold, and personal sites (jvns.ca, brandur.org,
   leerob.com) put recent writing right under a short intro. The closing "Browse by tag" row
   is hidden here, since Topics carries it. (Until December 2026 a vertical rule ran between
   the two, from the header's rule to the intro's.)
2. **Start here** across the column, laid out so its columns end together; how depends on how
   many picks the owner has curated (`startHereLayout`, `lib/reader.ts`, tested). The numerals
   carry the order in every layout.
   - **Lead and list** (4 or 5 picks): 01 is the lead in the left column, its title at 32px
     Newsreader, its whole summary at 17px and its date and reading time in 13px faint mono,
     with 18px over its numeral (level with 02's) and 18px under its date, so its hover fill
     has as much room at the foot as at the head;
     02 onwards stack in the right column as titles, their summaries kept for screen readers
     only. With their summaries the list ran 226px below the lead; as titles, 33px (five
     picks) and 15px (four, the grid sharing the lead's extra height out among the rows).
     Each list row's fill takes its share of that height, text centred.
   - **Two columns** sharing their rows, read down the first (6 or more, an even count leaving
     no gap: 5px with six). Rows as below 1180px, summaries at two lines.
   - **Three across** (3 picks, 44px apart at the foot, the titles wrapping differently).
   The rule: the lead whenever its columns end within half a row of each other (the lead
   counts as 4 of the list's rows, `START_LEAD_ROWS`, measured: 253px against 63px rows;
   the 18px under its date since makes it about 271px, 4.3 rows, which picks the same
   layout for every count from 1 to 6, so the constant stands);
   otherwise whichever of two or three columns leaves less, two on a tie. Two columns of
   3 + 2 left 113px under the second, and a sixth pick or a filler weren't wanted.
3. **Series** three across. A short last row ends in an "all series →" link in the empty
   slot, with no box: a box with only a link in it read as a series with nothing in it. It's
   the section head's link (13px muted mono, underlined on hover), set where a card's text
   would be, on the same line as the row's "N parts" and in line with the text of the card
   above it (1px border plus 18px and 16px padding in from the slot's side and foot); only the
   words are the link, not the empty slot. It stands in for the section head's link, which is
   hidden. With a full last row the head keeps its link.
4. **All writing in two columns**, 48px apart with no rule. Months are never split; the
   columns read down the first and then the second, so newest-first still reads in order.
   `splitMonths` (`lib/reader.ts`, tested) breaks where the taller column is shortest, a month
   weighing its posts plus one; with the ten months of December 2026 that's Dec–Sep |
   Aug–Feb, 11px apart at the foot. Server-rendered as
   two `.archive-col`s, which below 1180px simply follow one another.

The header and footer content sit at the wide column's edges; the header's scrolled edge is
as on every page. Below 1180px the Latest panel and the "all series" card are hidden and the page is
the one column, unchanged.

**Section head** — flex row: a 12px uppercase mono label at left (an `<h2>`, for the page outline), an optional "all posts →" at
right. No rule underneath: a title belongs to what follows it, and a rule would cut it off. (The
same goes for the resume's section labels, on screen and on paper.)

**Post list item** — a two-column grid, 104px date column plus flexible title column, 13px
padding above and 15px below (the title's first line sits in the taller line box of the 16px
text around it, so this leaves the same space over the capitals as under the last line's
descenders, within a pixel, inside a hover fill), and no rule between items: the padding
separates them. Date is 13px mono in `--fg-faint` with tabular numerals; title is
19px/500 Newsreader in `--fg-heading`; a 14px muted excerpt sits underneath. The same row lists series,
parts and tags, with "4 posts" or "Part 2" (`.aside`, styled as the date) in the first column. The whole row is the link. On hover the
title turns `--accent`, and a row with an excerpt also fills with `--surface` out to the
column's edges (120ms; no transition under reduced motion). The archive's index rows only
change colour. Below 600px the grid collapses to a single stacked column.

**Article** — date · reading time in 13px mono, in the accent, *above* the title (there's no genre label).
A post in a series has a second mono line under it, "Part 2 of 4 · <series>", linking to the
series. Then the h1, and the description as a **standfirst**: Newsreader italic, 20px (17px on
phones), 1.45, `--fg-muted`. Then **Contents**, in one of two places by width. As a rail
(from 1180px) it sits in the empty margin and costs the reader nothing, so any post with 3+
sections (h2s and h3s) has one. As a box at the top (below 1180px) it pushes the article down,
so only a long post earns it: 1,200+ words and 4+ sections. The list is rendered once; a post
with the rail but not the box marks it `rail-only`, hidden below 1180px, so nothing above the
article moves (`showContents` and `showContentsRail` in `lib/reader.ts`). The box: a `<details>`,
closed, unruled (it's part of the title block), its summary the 12px label with `+`/`−`, opening to the h2s and h3s
(h3s indented 18px) as 15px muted links. From **1180px** the same list, rendered once, is a
**rail** in the margin right of the column: fixed, 40px clear of the column (640 + 2 × (40 + 200) =
1120px, so ~30px is left to the window's edge), its top clearing the 56px sticky header by
`--page-top`; the script opens it. 13px Inter in `--fg-faint`, h3s indented, with no track
under them (until December 2026 a 1px hairline ran down the rail's left edge);
the section being read (the last heading above a line 30% down the window, found by an
IntersectionObserver) is in the accent with `aria-current="true"`, and marked by one 3px bar on the rail's left edge (`aria-hidden`), standing alone
(without the script, the item's own 3px border, on the same pixels), that slides to it and takes its height: transform only, 280ms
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
the lazy image loads.

**Full-screen figures** — every Mermaid diagram, Excalidraw drawing and picture in a post gets
an expand control on a row under it, right-aligned, never over the drawing: the 16px
four-corner icon alone, `--fg-faint`, `--accent` on hover, no border or fill, always shown on
every device. Its target is 24×24px (WCAG 2.5.8), its top on the drawing's bottom edge, and the
icon's drawn right edge is flush with the drawing's (the padding reaches past it). It has a
`title` tooltip that matches its name. Under a Mermaid diagram it shares the caption's row,
caption left and icon right, centred on the caption's first line (a long caption wraps beside
it), and the row is no taller than the caption: where the caption's line is under 24px the
target hangs into the margin below. With no caption it has a row of its own. A picture's (and
an Excalidraw drawing's) sits under it at the picture's own right edge, above any caption, in an
inline-block wrapper as wide as the picture, so the picture, its centring and its caption stay
put and what follows moves down by the row alone (about 17px). A click on the drawing opens it
too (`cursor: zoom-in`). The control is named "View diagram full screen", "View drawing full
screen" or "View image full screen", the last with the alt text after a colon when that's 80
characters or fewer. Left out, with no control and no click: a picture inside a link (it goes
where the link goes), a decorative one (`alt=""`), and one under 200px both ways (an icon, by
the width and height the publisher writes or, failing those, the loaded file). The viewer is a modal `<dialog>` filling the window on `--bg`: a
56px toolbar over a hairline holds the caption (or alt text) in 12px muted mono, cut to one
line, then zoom out, the zoom as a percentage (100% is the drawing's own size; a click fits it
again), zoom in, fill-the-screen (only where the Fullscreen API exists, so not on iOS) and close,
all 40px targets. The drawing opens fitted inside a 24px margin and centred. Wheel or trackpad
pinch zooms about the pointer, two fingers about their midpoint, a double-click or double-tap
goes between fit and 200% (twice the fit when that's under 1.6x it), and `+` `-` step through
round levels (…100, 125, 150, 200, 300…, and the fit) with `0` to fit; between half the fit (or
25%) and 800%. Drag or the arrow keys pan (shift for further); on an axis where the drawing is
smaller than the window it stays centred, and it can't be dragged off screen. The drawing is
laid out at its zoomed size rather than scaled, so an SVG is redrawn sharp and a photo uses its
full file; a photo isn't fitted past 100%. It shows the current theme's drawing (Excalidraw
inverted on dark) and follows the theme. Esc, close, or a click outside the drawing that wasn't
a drag closes it. Focus rings follow the hand: opened from the keyboard (Enter or Space on
the expand control), focus goes to close, ringed, and back to the control after, ringed; opened with a pointer,
focus goes to the stage (unringed, not a tab stop, so the zoom and pan keys still work), and a
pointer close puts it back on the expand control without a ring (`focus({ focusVisible: false })`). Esc is a
key, so it brings the control's ring back even after a mouse open. The page
doesn't scroll underneath. It fades in over `--dur-2` and out over `--dur-exit`; buttons, keys
and double-clicks ease the zoom over `--dur-2`, a wheel, pinch or drag follows the hand.
Reduced motion: nothing fades or eases. The expand control isn't printed.

Blockquotes are a 2px accent rule on the left with muted text, no italics, no quote marks.
Each prose h2 opens with an accent `§` (hidden from screen readers).
Tables are borderless except for hairline row separators, with mono uppercase headers.

**Lists** use @tailwindcss/typography's proportions. Items are 8px apart against 22px between
paragraphs, so a list reads as one unit. A lead-in line ("Steps:") sits 12px above its list.
Markers are lighter than the text: faint small squares for bullets, faint en dashes when
nested, and faint monospace numerals for ordered lists. Native markers are styled via
`::marker` rather than hidden, because Safari drops list semantics for screen readers when they're
removed. **Task lists** use a drawn 14px square checkbox with a hairline border and no radius.
Checked boxes are filled with `--fg`, and completed items turn `--fg-muted`.

**End of a post** — one zone (`.article-end`), 88px below the body (clearly more than the
48px above an h2, so it doesn't read as one more section of the post): the series box,
Related, the post nav and the foot, separated by 48px of space, not rules.

**Series box** — first in the end zone for a post in a series, unboxed. "PART 2 OF 4" label and the series title (a link),
then the previous and next parts in the post nav's two columns ("← Part 1", "Part 3 →").

**Related** — after the series box: a "Related" section head and three ordinary post-list
rows (date, title, excerpt): the posts sharing the most tags with this one, newest first among
equals, never the post's own series, filled with the newest posts when few share a tag.

**Post nav** — above the article foot when there are other posts: two columns, `← Older` left
and `Newer →` right as 12px mono labels over the post title (17px/500 Newsreader). Stacks
under 600px.

**Article foot** — "← home" left in 12px mono, the post's tags right. Wraps on narrow screens. On
series, tag and index pages, where it's the end zone on its own, 48px of space sets it off,
as it would inside a post's end zone.

**Footer** — no rule: 48px of space and its 24px of padding set it off, 72px in all, as
between zones. 12px mono, copyright left, `rss` and `github` right. Stacks on mobile.
The links are 40px-tall tap targets (padding, cancelled by negative margins, so nothing moves).

**Admin status strip** — on a post page an admin sees, under the admin bar, the post's state in
the bar's type (12px mono, lowercase, no full stop) in the notice's box, with `edit` at the
right: `live`, `draft · only you can see this`, or `scheduled · goes live Jan 7, 2030` (the
post's date, as lists write it). Case follows what a thing is: commands and links lowercase,
messages and headings in sentence case, section labels uppercase by CSS.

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
Drawn in Go (`backend/internal/og`) as the site's light theme: one paper (`--bg`, `#ffffff`)
to the card's edges, ruled across its top and its foot 36px in from every edge, and nothing
else round the text (the site itself dropped its header and footer rules in December 2026;
a card stands alone in a chat, a discrete thing, so it keeps its frame): no marks, no edges down the
sides, no mat. The rules are 2px of `--hairline`: the site's 1px rule at twice the size, as
chat apps show the card at about half, where 2px comes out at 1.33:1 on the paper, about the
site's own rule (`--rule`, 1.32:1). Cards are also shown smaller: shrunk to 400px wide, 2px
still measures 1.20:1, where 1px of `--rule` faded to 1.07:1; 3px read heavier than the
site's rule at half size (1.38:1). Full-strength `--hairline` rather than `--rule`'s 85%, as
in print, for the same reason. On a white chat background the paper itself all but
disappears, so the two rules are what frame the card there. Light only: a chat app shows the
card the same whatever its own theme, and the light card is the site's first impression.
(Until December 2026 the card was a sheet on a mat, edged, with an oxblood cross on each
corner, then briefly one paper with an oxblood plus at each rule's end; the marks went with
the site's.) `og_test.go` checks the paper to the corners and down the sides, the two rules
at their weight, and that no accent sits outside the text. The favicon's `a.`
sits top left in Geist Mono SemiBold, paper-coloured on an 88px `--accent` tile (8.6:1). The
title is `--fg-heading` (16.0:1 on the paper), in Newsreader SemiBold at the largest of 112/96/80/68px it fits (2 lines at 112 and 96, 3 below,
then "…"), and for posts a footer with the date and reading time in Inter 36px, `--fg-muted` (6.9:1).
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

- Contrast on the paper (`--bg`), light / dark: body 15.5 / 12.1; headings 16.0 / 16.0;
  `--fg-muted` 6.9 / 6.2; `--fg-faint` 6.2 / 5.5 (the rail, the archive's days, Latest's
  meta); accent (links, labels, meta) 8.6 / 8.1; link hover 11.4 / 10.7. On `--surface`, the
  darkest ground text sits on: `--fg-faint` 5.5 / 5.0, accent 7.7 / 7.3. Every text token
  passes WCAG AA on every ground. A form field's border, `--control`, is 3.7 / 3.3 (WCAG
  1.4.11's 3:1; `--hairline` is 1.4 / 1.4).
  Borders that enclose things are decoration and don't need 3:1: a panel is told apart by its
  backdrop. Verify any new token before adding it.
- The theme toggle carries `aria-label`; the current nav item carries `aria-current="page"`.
- Focus states use the browser default outline — do not remove it.
- **JavaScript budget: the theme script, the small site script (toggle, nav state, copy
  buttons, link previews), the contents rail (`lib/contents-rail.ts`, bundled), and Astro's `<ClientRouter />`.** No UI framework runtime ships to the reader;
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
- **Series cards:** the border and the title turn the accent, 120ms. No lift, no shadow.
- **Contents rail:** one indicator slides to the section being read and settles (§4, Contents).
- **Theme toggle:** the page crossfades between palettes in 220ms with
  `document.startViewTransition`, element transitions held meanwhile; instant where view
  transitions don't exist. Nothing else moves; the icon turns over without spinning.
- **Navigation:** the 120ms crossfade of `<main>` (§8). Going home or leaving it from 1180px, the
  wordmark and nav slide 240px out to the wide column's edges or back in, in the same 120ms
  (named view-transition groups, set only while ClientRouter navigates). A plain crossfade showed both wordmarks and both navs, 240px apart,
  ghosted. Keeping the header fixed at 640 on the homepage was tried again once the sheet went:
  the wordmark then sits 240px in from the text it heads (x≈418 against 178 at 1440) and
  reads as misplaced, so the header follows the column. A shared-element morph of a post's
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
entrances or fade-ins of content, parallax, decoration that animates on scroll, looping or
auto-playing motion, and staggered entrances on page load.

**Reduced motion** (`prefers-reduced-motion: reduce`) is one switch at the end of
`global.css`: every transition and animation, admin's included, runs in 0.01ms (so
`transitionend` still fires), loops stop, scrolling is instant, and view transitions don't run.
`::details-content` has its own rule, and script motion (the indicator's smooth scroll,
`lib/motion.ts`) checks the query itself.

## Link previews

Hovering a link in running text (mouse only) shows a small card after 400ms: a mono
label (the path, or the site's name), the title, and up to three lines of
description. Square, hairline border, `--bg` with a soft shadow, text only: no images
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
