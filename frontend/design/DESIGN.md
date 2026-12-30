# anuragpradhan.dev — design spec

This describes the site as the code draws it: Kamal's redesign (December 2026), merged in #15.
The live implementation is [`../src/styles/global.css`](../src/styles/global.css) and the
components' own `<style>` blocks. When this document and the code disagree, the code wins and
this document should be corrected. Kamal drew the homepage, Writings, a post, About, the search
menu, the header and the footer. **The homepage's lower half isn't his layout any more**:
since December 2026 his banner and profile open it as he drew them, and under them stands his
Writings shelf with a switch over it (owner's mocks, not Kamal's) where Latest, Series and the
archive were. It reuses his shelf, type, tokens and measurements; the arrangement is ours. The
resume, Series, Topics, a series or topic page, Not found,
login, the MCP sign-in and the admin came later: they extend his redesign with his components
and measurements, but he didn't draw them. [`boat-dev-design-notes.md`](./boat-dev-design-notes.md) and
[`mockups/`](./mockups/) are kept as the original references; the site has moved on from both.

**Principle:** documentation written by someone with taste, not a landing page. Content first,
chrome quiet. Near-black ink on a warm paper, one family of type (Geist Serif, Geist, Geist
Mono), square corners, and **one accent colour**, the hero banner's blue, for the site's own
voice: links, labels, the wordmark's `.dev`. The colour that isn't the accent lives in pictures:
the book covers and the series and topic covers. Borders enclose a discrete thing (a card, a chip, a code
block, a button); the homepage and About divide nothing with rules, and space keeps their parts
apart.

---

## 1. Colour

All colour lives in custom properties on `:root`, with `.dark` on `<html>` swapping the palette.

```css
:root {
  --bg: #fffefb;           /* the paper: the page, and anything laid on it */
  --fg: #111111;  --fg-heading: #111111;
  --fg-muted: #54514b;  --fg-faint: #605c55;
  --accent: #3454b0;       /* the banner's blue (lib/hero-banner.ts) */
  --link: var(--accent);  --link-hover: #27408b;
  --hairline: #d6d1c4;  --surface: #efece4;  --selection: #cdd8fb;
  --control: #8a8478;      /* a form field's border: 3.7:1 */
  --rule: color-mix(in srgb, var(--hairline) 85%, transparent);
  --rule-row: color-mix(in srgb, var(--hairline) 70%, transparent);
  --scrollbar: #d6d1c4;  --scrollbar-hover: #a8a294;
}

.dark {
  --bg: #17181b;
  --fg: #cdcbcb;  --fg-heading: #f2f1f1;
  --fg-muted: #aaa8b0;  --fg-faint: #9d9ba3;
  --accent: #6c8ffa;  --link-hover: #a5bbff;  /* the same blue, lighter */
  --hairline: #30333a;  --surface: #1d1f23;  --selection: #1b2a5e;
  --control: #666972;      /* 3.2:1 */
  --scrollbar: #30333a;  --scrollbar-hover: #4f525a;
}
```

**One background.** The page is one paper, `--bg`, edge to edge: `html` and `body` both paint
it, and nothing is drawn beside the column. Text sits on the paper or, in code blocks, chips
and a hovered row, on `--surface`, its darkest ground. `--fg-faint` still passes WCAG AA there
(5.6:1 light, 6.0:1 dark), because it carries real information: dates, reading time, the
contents rail. `--control` is the one border that has to be found, not just seen: a form
field's, and the hovered chip or pager square (WCAG 1.4.11, 3:1). `--hairline` (1.5:1) is
decoration.

**The accent** (`--accent`, `#3454b0`; `#6c8ffa` in dark) is the blue end of the hero banner's
contour lines. It marks links and their hover, the wordmark's `.dev`, section labels, the `§`
before each prose h2, the blockquote rule, the current item in the contents rail, the series
menu's "Reading", the journey line you've scrolled past, hover on titles and tag icons, the
focus ring and (as a tint) text selection. Body text, headings, dates and the nav stay neutral.

**Colours that aren't tokens**, all in pictures or status, never in text you read:
- the banner's contour lines, from violet `rgb(61 58 134)` to the blue `rgb(52 84 176)`
  (`lib/hero-banner.ts`), brightened 1.55× on the dark page;
- each book's cloth (`CLOTHS`, `lib/bookshelf.ts`), with the ink `#1e1c22` drawn on it, the
  same in both themes;
- the series and topic covers' gradients (`SKIES`, `lib/skies.ts`), on Series' and
  Topics' covers and on each series' and topic's page;
- the "Open to conversations" dot, green `#2f9e64` (`#4cc988` in dark);
- a fine noise over every cover (`.noise`, 22%, `hard-light`).

**Corners are square everywhere**: cards, menus, chips, buttons, covers, code. The one rounded
corner is the homepage's photo (12px). A school logo on the dark resume sits on a white disc,
because logos are drawn for a light page.

### Theme resolution

1. An inline `<script>` in `<head>`, before any paint, reads `localStorage.theme`, falls back
   to `prefers-color-scheme`, and sets `.dark` on `<html>`. It runs again after every
   ClientRouter swap, so a navigation never flashes the other theme.
2. The header's toggle (a sun in light, a moon in dark) flips the class and stores the choice.
   The same scripts keep `<meta name="theme-color">` in step with the paper (`#fffefb` /
   `#17181b`), so a phone's browser chrome follows the toggle.
3. The toggle's `aria-label` and `title` name the theme it switches *to*.

## 2. Typography

One family, self-hosted by Astro's Fonts API (`astro.config.mjs`) with metric-matched fallbacks:

| Face | Source | For | Loaded |
|---|---|---|---|
| Geist Serif 400 | Fontsource | every headline | preloaded, every page |
| Geist 400–600 (variable, upright) | Google | everything you read, and the printed resume | preloaded, every page |
| Geist Mono 400, 500, 700 | our subset (`src/assets/fonts/geist-mono/`) | dates, labels, nav, the wordmark (500), code (700 for the syntax theme's bold) | 400 and 500 preloaded; 700 on use |

**Geist Serif has one weight**, so headlines stand out by size, not weight. `html` sets
`font-synthesis-weight: none`, so a browser never fakes a bold serif. Geist has no italics
loaded; rare `<em>` gets a synthesized slant.

| Role | Family | Size | Weight |
|---|---|---|---|
| The homepage's name (h1, beside the photo) | Geist Serif | 42px (31px phone) / 1 | 400 |
| About and Not found titles | Geist Serif | 50px; 64px from 1180px; 42px phone | 400 |
| Resume title | Geist Serif | 50px (42px phone); on the sheet and paper 30pt | 400 |
| Post title (h1) | Geist Serif | 45px (34px phone) / 1.12 | 400 |
| Page title (h1: Series, Topics, a series or topic; admin, login, MCP sign-in, the editor's title) | Geist Serif | 45px (34px phone) / 1.12 | 400 |
| Prose h2, after an accent `§` | Geist Serif | 28px (25px phone) / 1.25 | 400 |
| Prose h3 | Geist Serif | 22px / 1.35 | 400 |
| Cover titles (Related, four on a series or topic page) | Geist Serif | 19px (17px phone); Related 18px | 400 |
| Cover titles three across (a series' or topic's posts, Not found's newest) | Geist Serif | 24px from 1180px, 19px below (17px phone) | 400 |
| Series and topic cover names | Geist Serif | 28px, on the cover | 400 |
| Journey entry title | Geist Serif | 22px (20px phone) | 400 |
| Admin form section titles | Geist Serif | 22px | 400 |
| Resume role and project titles | Geist | 16px; on the sheet and paper 10.5pt | 600 |
| Standfirst | Geist | 18px (17px phone) / 1.55, `--fg-muted` | 400 |
| Body, prose | Geist | **17px / 1.7** | 400 |
| Homepage list titles (under the shelf) | Geist | 15px / 1.45 | 400 |
| Homepage list group names (a series, a topic) | Geist Serif | 23px / 1.25 | 400 |
| Shelf group names (under the board) | Geist | 10.5px / 1.35, `--fg-muted` | 400 |
| Code blocks | Geist Mono | 13px | 400 |
| Dates, meta, counts | Geist Mono | 12–13px | 400 |
| Nav, footer | Geist Mono | 13px / 12px | 400 |
| Section labels ("JOURNEY", Standalone's topics) | Geist Mono, `--accent` | 12px, uppercase, 0.08em | 400 |

**Size type by x-height, not px.** Geist Serif's x-height is about 0.48 of its size, Geist's
0.53. So the 22px h3 (x 10.6) sits clearly above the 17px body (x 9), and the 28px h2 (x 13.4)
above that. Space above a heading is twice the space below it, so it belongs to the text it
opens. The body is 17px with a 1.7 leading: about 72 characters a line in the 592px column,
about 40 on a 390px phone, paragraphs 1.3em apart. Bold takes `--fg-heading`.

Headings use `text-wrap: balance` and paragraphs `text-wrap: pretty`. A hyphenated word in a
title stays on one line.

**Links** are underlined, never colour alone: 1px at a 3px offset, the underline at 35% of the
link colour. On hover the colour goes to `--link-hover`, the underline solid, and it draws in
to 2px. The nav and the wordmark have no underline until hovered, when one fades in, rising
from 6px to 3px.

**Weights stop at 600.** Nothing heavier on the page, except Geist Mono 700 in the generated
syntax theme (`code.css`).

## 3. Layout

- **Two widths.** One column, `--measure-read`: 640px with 24px gutters (592px of text). The
  homepage, a post page, About, the resume, Series, Topics, a series or topic page, Not
  found and the admin's All posts take Base's `wide` prop, and from 1180px `body.wide` sets
  `--measure` to `--measure-home`, **1120px** (1072px inside the gutters); the header's and
  footer's content follow it, so the header doesn't move between pages. The resume is a
  third case: below 860px it sets its content back to the 640px column, and from 860px it's an
  A4 sheet, 210mm wide, centred under the wide header (a post keeps its 640px track in its
  grid, below). Below 1180px `wide` changes nothing. Login, the MCP sign-in and
  the admin's other pages keep the 640px column, and the editor's writing column stays as wide
  as a post.
- **A post from 1180px** is a grid on the wide column: the contents in the left track,
  sticky, and the post itself (meta line, cover, title, body, end) in a 640px track on the
  right, 56px from it.
- **Square corners** (§1). **Shadows** only on things that float over the page: the link
  preview, the profile hover card, the series menu, and in the admin the toast and the publish
  panel. The command menu sits on a dimmed backdrop instead.
- **Rules.** The homepage, About and Not found draw no rules between sections: space and the accent
  labels say where one starts (88px before About's Journey, 60px on a phone; the homepage's
  switch 72px under the profile, 52px on a phone). Outside
  `.home`, `global.css` still rules a section that follows another (`.section ~ .section`),
  but no public page has two such sections today. Post lists aren't ruled between rows; a
  prose table's rows are (a table is a grid). A prose `hr` is space alone (48px). The header gains a 1px
  `--rule` along its foot once the page has scrolled (a scroll timeline, no script; a browser
  without scroll timelines shows none). Boxes in `--rule`: code blocks, chips, the pager's
  squares, the search button and command menu, the journey arrows and logo tiles, the link
  preview and the viewer's bar. Form fields are boxed in `--control`.
- **Vertical rhythm:** a 56px header, then `--page-top` (56px, 48px on phones) above every
  page's first line; 48px from a post's body to its end, and 48px between the parts there;
  the footer 48px below the content plus its 24px padding.
- The body is a flex column, so on short pages the footer stays at the bottom of the window.

## 4. Components

**Header** — 56px, sticky, solid `--bg`. The wordmark `anuragpradhan.dev` in Geist Mono 500 at
left, the `.dev` in the accent (below 440px the wordmark is just `anurag`). At right:
`about` and `resume` in 13px mono `--fg-muted`, the current page's in `--fg` with
`aria-current="page"`; the **search button** (a magnifier and `⌘K`, or `Ctrl K` off a Mac, in
a 30px hairline box); the **theme toggle**, an 18px sun or moon in a 40px target. Below 480px
everything tightens; below 350px `resume` leaves the nav (it's in the command menu and on
About). Nav links have padding for about 40px tap targets.

**Search, the command menu** (`lib/command-menu.ts`, `styles/command-menu.css`) — ⌘K or Ctrl K
on every page but the bare ones, or the header's button. A native modal `<dialog>`, 600px wide
at most, 14vh from the top, square with a hairline border, over a backdrop at 35% black (60%
in dark). A 56px input (17px Geist) with an `esc` key at its end, then a combobox list moved
through with the arrow keys while the input keeps focus; Enter opens the selection (⌘/Ctrl
Enter, or a profile link, in a new tab; Switch theme flips the theme). Empty, it lists **Latest** (four newest posts), **Go to** (Home, Series,
Topics, About, Resume) and **More** (Switch theme, and the profile links). Typed, it
searches `/search.json` (`lib/search.ts`): every word must match, title-word starts first,
then words inside titles, then the hidden text; at most 12. A post's row shows its book cover
as a small tile in its cloth. `/search.json` is fetched on first hover of the button or first
open.

**Homepage** (`pages/index.astro`, `lib/shelf-views.ts`): on the wide column, top to bottom:
1. **The hero banner** (`.hero-banner`, `lib/hero-banner.ts`): a contour map as wide as the
   column, 210px tall (150px and edge to edge on a phone), right under the header, its lines
   fading into the page from 30% down. Only the ink is drawn, on a clear canvas, so it sits on
   either paper. With WebGL and without reduced motion it moves (`lib/banner-motion.ts`): the
   ground drifts, a hill rises under the pointer and a click sends a ripple out. Otherwise it's
   drawn once per size. It runs only on the homepage and stops when you leave; the view
   switch swaps the shelf without a page load, so it runs on through a switch. Hidden from
   screen readers and in print.
2. **Profile** (an h-card): a 100px photo (76px on a phone) with the site's one rounded corner,
   in two layers (the person cut out over the flowers) that tilt apart toward a mouse pointer
   (`tiltPhoto`; not on touch or under reduced motion). Beside it the name (the page's one
   h1, 42px serif), "Software Developer at Clueso" with Clueso's logo, and the place; at the
   row's right, "Open to conversations" after a blinking green square (on a phone it runs
   under the photo, the full width). Then a two-line bio, and a row of actions: **Say hello
   ↗** (a bordered button that fills with the ink on hover), the contact icons (Tabler
   outline, in 40px targets, `rel="me"`, so no `rel="me"` head links), and **Resume** after a
   hairline (not on a phone, where it's in the header). Hovering or focusing a social icon
   opens its **profile card** after 250ms: avatar, name, handle, bio, the network's counts
   (`lib/profiles.ts`). Mouse and keyboard only; not on touch or under 640px. The email links
   sit inside `<!--email_off-->`, so Cloudflare leaves the address as written.
3. **The switch**, 72px under the actions (52px on a phone), a little less than the old
   section step, so at 1440x900 the shelf starts in the first screen: three mono links in one `--rule` box, as the journey's arrows are boxed,
   13px, 40px tall: **Topics** (`/`, the default), **Series** (`/?by=series`), **Most Recent**
   (`/?by=recent`).
   The current one is filled with `--surface`, its text the accent (5.9:1 / 5.5:1), and
   carries `aria-current="page"`. They're real links the server renders, so each view works
   without script, can be shared and survives a reload; any other `?by=` (`topics` included)
   is Topics. With
   script (`lib/view-switch.ts`) a click fetches that page and swaps in its shelf and list
   where they stand, with no page load and the window kept where it was; the address changes
   in place (`replaceState`), so the view comes back on Back from a post and on a reload,
   but choosing a view isn't a step of its own in the history. Every view's canonical is
   `/`. At the switch's right, quietly, "all series →" in Series and "all topics →" (to
   `/topics`) in Topics, in the section head's 12px mono.
4. **The shelf** (`components/Bookshelf.astro`, `lib/bookshelf.ts`): Kamal's Writings shelf.
   Every published post as a book; drafts never stand on it, even for an admin. A book's
   spine is as thick as the post is long and its height varies a little; no two share a
   cloth. Each cover carries an abstract drawn only in strokes, with its topic up the side.
   Everything follows from the post, counted from the oldest, so publishing a new one never
   redraws the others, and a book keeps its cloth, height, drawing and topic in every view.
   One book is always open, showing its 196px cover: on load, the view's first (in Most
   Recent the newest), so the shelf starts at its left edge, where the list starts. Pointing at or
   tabbing to another opens it instead. On touch the first tap opens a book and the second follows it.
   The views stand the books differently:
   - **Topics**: Writings' grouping exactly: each post's first tag, unless that would leave
     it alone on a shelf, fullest group first.
   - **Series**: each series in the order set in the admin, its parts in order, then every
     post in no series as one group, "Standalone", ordered by topic. A post is in one place
     only (the first series that has it).
   - **Most Recent**: every post newest first, one run with no gaps and no names.

   Groups stand 35px apart, the board runs unbroken under them, and each group's name sits
   under the board in 10.5px muted Geist, two lines kept for it, broken greedily
   (`text-wrap: wrap`, since WebKit's `pretty` spends a third line to even out two). Its box is
   sized from an estimate of the text taken 12% wide (`LABEL_SLACK`), so an engine that sets a
   little wider still fits two lines. `layoutShelf` sizes the
   spines per view so the shelf fills the 1072px column exactly with its thinnest book open,
   and the last group takes up the few px a thicker open book leaves, so the row is 1072px
   whichever book is open (the
   spines are thinner in a view with more groups), and gives a group too thin for its name a
   wider gap after it, so every name reads in full, 12px clear of the next, whichever book is
   open. Spines stop at 12px on average: past that (about 40 posts in Topics today) the shelf
   is wider than the column and scrolls sideways, as it does below 1180px. A thin spine sets
   its title down to 9px rather than clip it. A scrolling shelf fades at an edge (40px) while
   there's more past it (`lib/shelf-scroll.ts`), starts with the open book in view (an inline
   script places it before the first paint), and brings a book opened from the list into
   view. It scrolls sideways only: `overflow-y: hidden`, so a wheel over it always moves the
   page (6px of padding on top keeps the tallest book's focus ring inside). No
   `overscroll-behavior`: it traps the wheel in Chrome. When the whole row fits the column
   (from 1180px, unless there are so many posts that it's wider; the server knows the row's
   width and marks the shelf `data-fits`), the shelf isn't a scroll container at all:
   `overflow: clip`, which cuts at the same padding box `hidden` does, so nothing moves.
   Being a scroll container was what cost frames: on the owner's laptop (Chrome, M4 Pro,
   1920x1000 at 2x), scrolling the page 500px and back with the pointer over the books
   dropped 10 to 26 of about 145 frames, and 0 to 3 with `clip`; hover styles, the noise and
   the books' transitions made no difference.
5. **The list**: the same posts under the shelf, grouped as the shelf is, titles in 15px
   Geist with their dates in 12px faint mono, two columns from 1180px (a group isn't split,
   except Most Recent and Standalone, which run on). Group names are 23px serif h3s; Standalone's
   topics are accent mono labels (h4) inside it. Pointing at a title opens its book. An admin
   also sees drafts and scheduled posts here, each in its place with its status tag and an
   `edit` link on every row.

With nothing published the page is "Nothing published yet."

**Start here isn't shown.** It is still curated in the admin (`/admin/start-here`), the editor's
settings drawer and over MCP, and `/api/home` still returns it, but no public page renders it.
This is a known gap, left as it is.

**Writings** (`/writings`) redirects permanently (301) to `/`, whose default view is its
grouping; it isn't linked anywhere.

**Post page** (`pages/blog/[slug].astro`):
- **Meta line**: date and reading time in 13px faint mono. For a post in a series, at its right
  end, the **series chip**: the series' name, "2/4" in a small box and a caret, in a bordered
  chip. It's a `<details>` menu: under the chip, a panel with the series' name, every part
  numbered (the current one filled, with "Reading" in the accent), and "View series →". A
  click outside or Escape closes it. On a phone the chip starts its own line.
- **Wide cover** (`components/WideCover.astro`): the post's book cover turned 16:9 above the
  title, sized from its own width, with the topic up the side, the drawing, the title and the
  author. Hidden from screen readers. A draft has no book yet, so no cover.
- **Title** (45px Geist Serif) and the **standfirst** (18px Geist, `--fg-muted`).
- **Contents**, one list in two places. From 1180px a **rail**: the left track of the post's
  grid, sticky 96px from the top, for any post with 3+ sections; h2s and h3s (h3s indented
  16px, at 14px) in 15px `--fg-muted`, the section being read in the accent with
  `aria-current` (`lib/contents-rail.ts`: the last heading above a line 30% down the window,
  found by an IntersectionObserver). No marker is drawn beside it: the script still places its
  indicator element, which CSS keeps hidden, so the colour alone marks the section. A click
  smooth-scrolls to the heading and moves focus there. Below 1180px a closed `<details>` box at
  the top, for long posts only (1,200+ words and 4+ sections); a post with the rail but not the
  box marks the list `rail-only` (`showContents`, `showContentsRail`, `lib/reader.ts`).
- **Prose** (below).
- **End of the post**, 48px down, its parts 48px apart: the **series pager** (for a series of
  2+): "← Previous", every part as a 34px numbered square (the current one filled with the
  ink; hovering or focusing a number shows its title in a dark label above it), "Next →".
  Previous or Next stays in place but faded at the series' ends. Then **Related**: three posts
  as small covers three across (on a phone, a list with the cover at 96px beside its words),
  the posts sharing the most tags, newest first among equals, never the post's own series
  (`related`, `lib/reader.ts`).

**Series** (`/series`) and **Topics** (`/topics`) are the same kind of page, on the wide
column: the page title, the standfirst, then every series or topic as a cover (`Covers`, each
a `CoverArt`) on one grid, three across from 1180px, two from 641px, one on a phone, series
in the owner's order, set in the admin and the same as the homepage's Series view
(`seriesCovers`, never sorted: a test holds it), topics most written about first (equals keep
the homepage's order). A
cover is 3:2, a soft gradient under the books' noise and ink, its name in 28px serif (an h3,
under a hidden h2) and its count in mono ("5 PARTS", "12 POSTS"); a topic's also carries its
Tabler icon (`TagIcon`), 22px, quietly at the foot on the right in the cover's ink. What it's
about follows under the cover, muted, with an arrow that steps right on hover; the whole item
is the link. Gradients go by place (`skyFor`): five in turn, so no cover has its neighbour's,
across or down, at three, two or one columns (a test holds it). The longest names fit at every
width.

**A series** (`/series/[slug]`) and **a topic** (`/topics/[slug]`): on the wide column. The
intro: a mono meta line ("Series · 4 parts", "Topic · 7 posts", the first word linking to the
index), the h1 and the standfirst; beside them from 1180px (two halves, as About's), under
them below, its cover from the index page, in the gradient it has there (`.cover-intro`).
Then the posts: a series' **Parts** in order as covers three across (`LatestCovers`, `even`),
"PART 2" in faint mono over each title; a topic's **Posts**, newest first. On a phone, his list
form, the cover beside the words. Exactly four would leave one alone on a second row, so four
go `four` across from 1180px, in four equal columns with 19px titles, and two across from 641px.
`/tags` and `/tags/<slug>` redirect permanently to them, the query kept; an unknown slug is a
404 at once. Readers never see the word "tag"; it stays a hidden search word for Topics in the
command menu.

**About** (`pages/about.astro`): on the wide column, as Kamal drew it, with no rules
(`.home`). Top to bottom:
1. **The intro** (`.about-intro`): from 1180px two halves: "About" (64px serif; 50px below,
   42px on a phone) on the left; on the right two paragraphs in 16px type, the second muted,
   then `resume.pdf` (the bordered mono button, a download) and "→ resume", in 12px mono.
2. **Journey**, 88px below: a timeline that scrolls sideways, newest first (`lib/journey.ts`,
`lib/journey-scroll.ts`). Each entry starts at an 11px square on a line; the line fills in the
accent behind you as you scroll, and the squares you've passed fill too. An entry is its dates
(12px mono), a 48px bordered tile with its logo (22px; a light and a dark file where it needs
both) or a Tabler icon, the title (22px serif) and what it was, then its paragraphs in 300px
columns (280px on a phone), as many as the column holds and part of the next, under the
fade. The head stays in sight while a long entry passes. Arrow buttons in
the section head (Later, Earlier) step through it, and the list is focusable, so the arrow keys
scroll it. The right edge fades while there's more. An entry marked `draft: true` shows,
dimmed, only in `pnpm dev`. In print the timeline is a plain column.

**Resume** (`/resume`): from 860px, where it fits, the page is the PDF's page at its size:
one A4 sheet, 210mm wide and at least 297mm tall, centred under the wide header, with the
`@page` margins (11mm 16mm 12mm) as its padding, white, a hairline (`#d6d1c4`) outline as its
edge and no shadow. Inside it everything is as printed (§5): type sizes, two columns, line
breaks, the `.dev` mark, the full contact text, dates, stack tags, order. The paper keeps the
print inks in the dark theme too, while the page around it stays dark. The PDF button sits
above the sheet at its right, an admin's draft notice at its left. A longer resume makes the
sheet taller; nothing fakes a page break. The sheet and print share one rule set (`@media
print, screen and (min-width: 860px)`), so they can't drift; the PDF is byte-identical to the
one printed before the sheet existed. In WebKit the sheet breaks lines as WebKit's own print
does, which isn't always as Chrome's PDF does.

Below 860px, one reading column (`--measure-read`, 640px), centred under the header and
footer, which stay at the wide measure (the page keeps `wide`, so the header doesn't move
between pages; the article sets `--measure` back to `--measure-read`, on screen only). Top to
bottom: the name (50px serif, 42px on a phone), the tagline, then the contact links as mono
words with the PDF button at their right (it wraps under them when they don't fit), then the
sections in `layout.screen`'s order. Section labels are the accent mono labels. A role's title
stays in the bold sans (in the light serif it would be quieter than the bold leads of its
bullets), with its dates at its right in faint mono and the place after them; on a phone the
dates go under the title. A project's link sits at the right of its title, named from its URL
(`github` for GitHub, otherwise the host, as `spintalk.tv`), and its stack follows its bullets
as small square outlined chips. Skill areas are the ink, their lists muted. A school's 40px
logo sits beside its entry. At every width `?draft` (an admin's draft, with a notice) and
`?draft=embed` (the editor's preview) still render, as do a draft role's tags, and the contact
list sits inside `<!--email_off-->`.

**Not found** (404 and any unknown post, series or topic): on the wide column. From 1180px the
intro is two halves, as About's: "Not found" at About's title size on the left; a line and
links home, to series and topics on the right. Then **Newest**: the three newest posts
as covers (`LatestCovers`, `even`). With the API down, the 404 still renders without them (an
unknown slug can't: its page has to ask the API whether the slug exists).

**Footer** — 12px mono, `--fg-faint`: the copyright at left, `rss` and `github` at right in
`--fg-muted`, in 40px-tall tap targets. Stacks under 600px.

**Admin status strip** — on a post page an admin sees the post's state in a notice under the
admin bar (12px mono, lowercase, no full stop) with `edit` at the right: `live`, `draft · only
you can see this`, or `scheduled · goes live Jan 7, 2030`.

### Prose

17px/1.7, paragraphs 1.3em apart. Each h2 opens with an accent `§` (read as nothing). Headings
get a `#` link from the renderer: faint mono at 0.75em, invisible until the heading is hovered
or the link focused, always shown on touch. Headings land 88px from the top when jumped to,
clear of the header.

Inline code is a quiet `--surface` tint at 0.85em that keeps its padding when it wraps. Code
blocks are framed by the renderer: `.code-block` (hairline border, `--surface`) holds a
`.code-head` naming the language (`text` when none) and the `<pre>` (13px, scrolling sideways).
The site script adds a `copy` button to the head: shown on hover or focus, always on touch,
"copied" for 1.5s. Code never takes ligatures, so `-->` shows as typed. Under 600px a `<pre>`
fades its right 28px so it reads as scrollable, and tabs are 2 wide.

Blockquotes: a 2px accent rule on the left, muted text, no italics. Tables sit in a scrolling
`.table-wrap`, 14px, each row ruled in `--rule`, with 12px mono headers that don't wrap. Lists follow
@tailwindcss/typography's proportions: faint small squares for bullets, faint en dashes when
nested, faint mono numerals; markers are styled with `::marker`, not hidden, because Safari
drops list semantics when they're removed. Task lists draw a 14px square checkbox; a checked
one is filled with `--fg` (its tick in the paper's colour) and its item turns `--fg-muted`.

**Figures** — an image alone in its paragraph with a markdown title renders as `<figure>` with
the title as a 12px faint mono `<figcaption>`. Every local image carries `width`/`height`, so
the page reserves its space before the lazy image loads.

**Mermaid diagrams** are drawn by mermaid.js in a browser, once per theme, in the site's palette
(`lib/diagram.ts`): near-black ink on the warm paper, nodes on `--surface`, borders a shade
deeper than `--hairline`, warm grey lines, and the accent only as a faint tint on notes. Dark
diagrams set their text in `--fg-heading`. Text in every box is over 13:1. The page shows one
drawing and hides the other with CSS. Excalidraw drawings are made for a light page and get an
inverting filter on the dark one.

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
put and what follows moves down by the row alone. A click on the drawing opens it too
(`cursor: zoom-in`). The control is named "View diagram full screen", "View drawing full
screen" or "View image full screen", the last with the alt text after a colon when that's 80
characters or fewer. Left out, with no control and no click: a picture inside a link (it goes
where the link goes), a decorative one (`alt=""`), and one under 200px both ways (an icon, by
the width and height the publisher writes or, failing those, the loaded file).

The viewer is a modal `<dialog>` filling the window on `--bg`: a 56px toolbar over a hairline
holds the caption (or alt text) in 12px mono, cut to one line, then zoom out, the zoom as a
percentage (100% is the drawing's own size; a click fits it again), zoom in, fill-the-screen
(only where the Fullscreen API exists, so not on iOS) and close, all 40px targets. The drawing
opens fitted inside a 24px margin and centred. Wheel or trackpad pinch zooms about the pointer,
two fingers about their midpoint, a double-click or double-tap goes between fit and 200% (twice
the fit when that's under 1.6x it), and `+` `-` step through round levels (…100, 125, 150, 200,
300…, and the fit) with `0` to fit; between half the fit (or 25%) and 800%. Drag or the arrow
keys pan (shift for further); on an axis where the drawing is smaller than the window it stays
centred, and it can't be dragged off screen. The drawing is laid out at its zoomed size rather
than scaled, so an SVG is redrawn sharp and a photo uses its full file; a photo isn't fitted
past 100%. It shows the current theme's drawing (Excalidraw inverted on dark) and follows the
theme. Esc, close, or a click outside the drawing that wasn't a drag closes it.

Focus rings follow the hand: opened from the keyboard (Enter or Space on the expand control),
focus goes to close, ringed, and back to the control after, ringed; opened with a pointer,
focus goes to the stage (unringed, not a tab stop, so the zoom and pan keys still work), and a
pointer close puts it back on the expand control without a ring (`focus({ focusVisible: false
})`). Esc is a key, so it brings the control's ring back even after a mouse open. The page
doesn't scroll underneath. It fades in over `--dur-2` and out over `--dur-exit`; buttons, keys
and double-clicks ease the zoom over `--dur-2`, a wheel, pinch or drag follows the hand.
Reduced motion: nothing fades or eases. The expand control isn't printed.

## 5. Print and resume.pdf

Printing gives a plain, light A4 page (`@page`: A4, 11mm 16mm 12mm), whatever theme the screen
shows. The print tokens are the light theme's on plain white: text and headings `#111111`,
`--fg-muted` `#54514b`, `--fg-faint` `#605c55`, links the accent `#3454b0` (clickable in a
PDF), rules `#d6d1c4` at full strength. Labels print in `--fg-faint` (print sets `--accent` to
it), so the blue marks only what can be clicked, except on the resume, whose section labels and
`.dev` are the blue. Every ink is over 6.6:1 on white and holds in black and white.

The header, footer, banner, contents, PDF button and expand controls aren't printed.

**The resume** is one A4 page at 10pt. The head runs across the top: the name in the display
serif at 30pt, weight 400, then `.dev` after it, smaller and spaced, in the blue. That `.dev`
is drawn, an inline SVG path (`components/resume/DevMark.astro`) inside a link to the resume's
`site`, so it is neither selectable nor extracted as text; on screen it shows only on the
sheet. Under the
name the tagline on one line, then the contacts in a row, muted with a hairline underline. The
body is the screen's two columns, 1.35 to 1 and 7mm apart: `layout.main` (experience) on the
left, `layout.side` (education, skills, projects) on the right. Section heads are 8pt uppercase
mono labels in the blue, unruled, 7mm apart. A role's title (10.5pt bold sans) has its short
dates at its right in 7pt mono and no place; education prints years only, then the place. A
project's link sits at the right of its title with no arrow, and its stack follows its 9pt
bullets as 6.5pt square outlined tags. Each skill area runs inline into its list, the area dark
and the list muted. A school's logo prints at 32px beside its entry; paper is light, so the dark
theme's white disc never prints.

The resume prints in the screen's variable Geist. Chrome's PDF writer can't subset a variable
font, so the text goes into the PDF as Type 3 glyphs; a static copy of Geist Sans printed that
way too and, worse, macOS's PDFKit then split its words when searching or copying ("Softwar / e
Enginee / r", 1 of 8 test phrases found), where the variable face gives 8 of 8. So there's no
separate print font. The API prints each published resume version through `/resume?print=`
(a token signed with the admin token) to `resume.pdf` (`backend/internal/resume/print.go`).

## 6. Metadata and SEO

Every page emits `<title>`, `<meta name="description">`, and a canonical URL. Post pages
additionally emit OpenGraph (`og:type=article`, title, description, published time),
`twitter:card` tags and `BlogPosting` JSON-LD; the homepage emits `Person` JSON-LD, whose `sameAs` mirrors its contact
icons' `rel="me"` links.

Every page has a 1200×630 share card (`og:image`, `twitter:card=summary_large_image`). Chat
apps show it at about half size with the page's title, description and domain printed beneath,
so the card carries only what reads at that size. Drawn in Go (`backend/internal/og`) in the
site's light tokens: one paper (`--bg`, `#fffefb`) to the edges, ruled across its top and foot
36px in from every edge in 2px of `--hairline`, and nothing else round the text. 2px is the
site's 1px rule at twice the size: at half size it comes out at 1.44:1 on the paper, about the
site's own rule (1.41:1); shrunk to 400px wide it's still 1.27:1, where 1px faded to 1.11:1
(Lanczos downscales of the card). On a white chat background the paper all but disappears, so
the rules frame the card there. Light only: a chat app shows the card the same whatever its
theme. The favicon's `a.` sits top left in Geist Mono SemiBold, paper-coloured on an 88px
`--accent` tile (6.8:1). The title is `--fg-heading` (18.7:1 on the paper), in Newsreader's
display cut (SemiBold, opsz 72, embedded in the Go binary) at the largest of 112/96/80/68px it
fits, and for posts a footer with the date and reading time in Inter 36px, `--fg-muted`
(7.8:1). The card's fonts predate the redesign's Geist family; see
`backend/internal/og/fonts/`. `og_test.go` checks the paper to the corners and down the sides,
the two rules at their weight, and that no accent sits outside the text.

Posts' cards are uploaded content-hashed beside their images; after changing `internal/og`,
redraw them with `go run ./cmd/publish --env production --redraw-cards`. Other pages use
`src/assets/og-default.png`, written by
`go run ./cmd/ogdefault ../frontend/src/assets/og-default.png`; it's imported, so its URL
carries a content hash. `apple-touch-icon.png` (180px) covers iOS, which ignores SVG favicons;
`favicon.svg` is `a.` on a near-black tile (white in dark). **This is the reason the site
server-renders**: a client-rendered SPA can't produce correct per-post tags for crawlers and
link unfurlers.

## 7. Accessibility

- Contrast on the paper, light / dark: body 18.7 / 11.0; headings 18.7 / 15.8; `--fg-muted`
  7.8 / 7.6; `--fg-faint` 6.6 / 6.5; accent 6.8 / 5.9; link hover 9.5 / 9.4. On `--surface`:
  `--fg-faint` 5.6 / 6.0, accent 5.9 / 5.5. Every text token passes WCAG AA on every ground. A
  form field's border, `--control`, is 3.7 / 3.2 (WCAG 1.4.11's 3:1); `--hairline` is 1.5 /
  1.4 and only decorates. Verify any new token before adding it.
- **Focus rings.** Every focusable thing shows a 2px ring in `--link` at a 3px offset on
  `:focus-visible` (WCAG 2.4.13's minimum width); covers, the series chip and the contents
  rail draw theirs in `--accent` at their own offsets. Never remove a ring. Focus moved by a
  pointer for a pointer action (the figure viewer's) is marked `.no-ring` and shows none;
  keyboard focus always does.
- The theme toggle and the search button carry `aria-label`s; the current nav item carries
  `aria-current="page"`; the series chip names the part and series; the pager's numbers name
  their parts. Decorative pictures (the banner, the covers, the wide cover) are hidden from
  screen readers.
- A skip link ("Skip to content") appears on focus.
- **JavaScript** ships as small scripts only: the theme script, the site script (toggle, nav
  state, copy buttons, link previews), the command menu and contents rail (bundled), the
  the homepage's banner, switch and shelf, the covers' drawings on hover, the journey's scroller, the series menu's
  close-on-outside-click, the figure viewer on a post that has something to view, and Astro's
  `<ClientRouter />`. No UI framework runtime ships to the reader.

## 8. Navigation

In-site navigation doesn't feel like a page reload: `<ClientRouter />` swaps the DOM in place,
every link is prefetched on hover (`prefetch: { prefetchAll: true, defaultStrategy: "hover" }`),
and the header and footer are `transition:persist`. The new page replaces the old in one
step, with no crossfade: nothing is named for a view transition, the root included
(`:root { view-transition-name: none }`), so although Astro's router still wraps the swap in
`document.startViewTransition` (it has no setting to stop that), the browser captures no
picture of either page and animates nothing. Capturing a long post whole at 2x was the suspected
cost. Every public page shares the header's width, so nothing in it moves. The theme toggle
names the root while it switches, so it keeps its crossfade. The theme script re-applies
`.dark` after every swap. External links
and the RSS link are full navigations.

## Motion

Motion is for **feedback, a change of state, or navigation**. Durations follow NN/g: 100–150ms
for hover and small feedback, 200–300ms for things entering or moving, exits shorter than
entrances. Only `transform` and `opacity` animate, except colours, underlines and a
disclosure's height.

| Token | Value | For |
|---|---|---|
| `--dur-press` | 100ms | a button held down |
| `--dur-1` | 120ms | hover and small feedback: colour, underline |
| `--dur-exit` | 150ms | things leaving; text crossfades |
| `--dur-2` | 220ms | things entering or opening; the theme crossfade |
| `--dur-move` | 280ms | travelling |
| `--ease-out` | `cubic-bezier(.2, 0, 0, 1)` | entrances and most transitions |
| `--ease-in` | `cubic-bezier(.4, 0, 1, 1)` | exits |

**What moves:**
- **Links:** the underline darkens and draws in (3px → 2px), 120ms.
- **The hero banner** (homepage) drifts, rises under the pointer and ripples on a click (WebGL); one still
  frame under reduced motion or without WebGL.
- **The profile photo** (homepage) tilts toward a mouse pointer, its two layers parting (500ms out,
  140ms while following).
- **"Open to conversations"**: its square blinks, every 1.6s.
- **Covers:** hover or focus plays the cover's drawing once, 1.9s, each in its own way (the
  globe turns, the hourglass flips), still at both ends. Titles turn the accent in 120ms.
- **Series covers:** the arrow under the cover slides 4px; the cover stays put.
- **Books:** opening a book turns it over 460ms. Switching the homepage's view swaps the shelf and list at once: no motion of its own.
- **The series chip's caret** turns over as the menu opens; the pager's titles rise in 220ms.
- **The journey:** the line and squares fill as you pass; the arrows nudge 2px on hover.
- **Theme toggle:** the page crossfades between palettes in 220ms with
  `document.startViewTransition`, other transitions held; the sun shrinks and turns away as the
  moon turns in (320ms).
- **Navigation:** none; the page swaps in one step (§8).
- **Disclosures:** the contents box below 1180px opens by its height in 220ms and closes in
  150ms (`interpolate-size`), instant where unsupported.
- **Admin:** toasts and notices fade and rise in; save status crossfades; a button fills with
  the ink on hover, as "Say hello" does, and gives a pixel while pressed.

**Reduced motion** (`prefers-reduced-motion: reduce`) is one switch at the end of `global.css`:
every transition and animation runs in 0.01ms (so `transitionend` still fires), loops stop,
scrolling is instant and view transitions don't run. Script motion (the banner, the covers'
drawings, the photo's tilt, the rail's smooth scroll) checks the query itself.

## Link previews

Hovering a link in running text (mouse only) shows a small card after 400ms: a mono label (the
path, or the site's name), the title, and up to three lines of description. Square, hairline
border, `--bg` with a soft shadow, text only: no images from other sites. It sits under the
link, flips above near the bottom of the screen, and stays inside the text column. Only links
in running text get one: a post's `.prose`, and paragraphs marked `data-previews` (About's
intro and journey text). Cards, lists, nav, headers, footers and the contents never do; nor do
downloads, files, footnotes, heading anchors or in-page `#` links. `data-no-preview` opts a
part of the text out.

Pages on this site are previewed from their own `<meta>` tags. Other sites go through
`/link-preview?url=…` (`src/lib/link-preview.ts`), which fetches only public https addresses
and returns text.
