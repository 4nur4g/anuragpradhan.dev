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
  --fg-muted: #6b6b6b;  --fg-faint: #9a9a9a;
  --link: #2563eb;  --link-hover: #1e40af;
  --accent: #5ac8fa;
  --hairline: #e0e0e0;  --surface: #f7f7f7;  --selection: #dcebfc;
}

.dark {
  --bg: #141415;  --bg-elevated: #1a1a1c;
  --fg: #cdcbcb;  --fg-heading: #ffffff;
  --fg-muted: #8f8d93;  --fg-faint: #6a6870;
  --link: #7fb0ff;  --link-hover: #a8caff;
  --accent: #5ac8fa;
  --hairline: #2a2a2c;  --surface: #1c1c1e;  --selection: #1f3350;
}
```

Light values come straight from boat.dev's marketing CSS; dark values from its dashboard's
`.dark` theme, with links lightened to stay legible on `#141415`.

A `.matrix` theme (`--bg: #060f09`, `--fg: #c2ffd2`, accent `#30ff7a`) exists in boat.dev's
dashboard and would drop straight into this token structure. **Not in scope** — noted only
because the architecture makes it a fifteen-line addition later.

### Theme resolution

1. Inline `<script>` in `<head>` — before any paint — reads `localStorage.theme`, falls back to
   `matchMedia('(prefers-color-scheme: dark)')`, and adds `.dark` to `<html>`. This prevents the
   white flash; it must stay inline and synchronous.
2. A toggle in the header writes the choice to `localStorage` and flips the class.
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

Fonts load from Google Fonts (`Funnel Display` 400–700, `Inter` 400–600) with `display=swap`.
Monospace is the system stack — no webfont, no download.

Links are underlined with 1px thickness at 3px offset, never colour-only. The underline rests at
35% of the link colour and goes solid on hover, so links are findable without shouting.

Headings use `text-wrap: balance` and paragraphs `text-wrap: pretty`, which avoids lopsided titles
and single orphaned words. Keyboard focus shows a 1.5px ring in `--link` with a 3px offset.

## 3. Layout

- Single centred column, `max-width: 640px`, `padding: 0 24px`. That's 592px of text, about 70–75
  characters a line at the 17px article size, the comfortable reading range. At 720px, lines ran
  to about 89 characters.
- `border-radius: 0` everywhere. No exceptions in this design.
- **No shadows at all.** Separation is done with 1px `--hairline` rules.
- Vertical rhythm: 56px header, **80px above every page title** (the same on all pages, so nothing
  jumps during client-side navigation), 56px between sections, 96px before the footer.
- The body is a flex column, so on short pages the footer stays at the bottom of the window.

## 4. Components

**Header** — 56px tall, hairline bottom border. Wordmark `anuragpradhan.dev` in mono at left
(the `.dev` in `--fg-faint`, hidden below 360px so everything fits on a 320px phone); `work`
and the theme toggle at right. There's no separate post index: the homepage lists every post
under "Writing". The toggle is a 16px half-filled circle in the nav's colour,
with no box. Its `aria-label`/`title` name the theme it switches *to*.

**Hero** — h1 name, one or two paragraphs of bio (second one in `--fg-muted`), then a horizontal
link row. Link row items are mono, prefixed with a faint `→`. Only the word is underlined, never the
arrow.

**Section head** — flex row: an 11px uppercase mono label at left, an optional "all posts →" at
right, hairline underneath.

**Post list item** — a two-column grid, 104px date column plus flexible title column, 14px vertical
padding, hairline between items. Date is 12px mono in `--fg-faint` with tabular numerals; title is
15px/500 in `--fg-heading`; a 14px muted excerpt sits underneath. The whole row is the link; only
the title underlines on hover. Below 600px the grid collapses to a single stacked column.

**Article** — date · reading time in 12px faint mono *above* the title (there's no genre label),
then the h1, then `.prose`. Tags are 11px mono in a 1px hairline box. They sit in the article
footer next to "← home", because they aren't links and don't belong in the reading path.

**Prose** — 17px/1.7, `> * + *` margin of 22px. Inline code is a quiet `--surface` tint with no
border, at 0.85em, and keeps its padding when it wraps (`box-decoration-break: clone`). Tables sit
in a `.table-wrap` the renderer adds, so wide tables scroll inside it on phones instead of moving the
whole page; headers don't wrap. Code blocks use `--surface` with a hairline
border, 13px, `overflow-x: auto`, no radius. Inline code gets the same treatment at 13.5px with
1–4px padding. Blockquotes are a left hairline with muted text, no italics, no quote marks.
Tables are borderless except for hairline row separators, with mono uppercase headers.

**Lists** use @tailwindcss/typography's proportions. Items are 8px apart against 22px between
paragraphs, so a list reads as one unit. A lead-in line ("Steps:") sits 12px above its list.
Markers are lighter than the text: faint small squares for bullets, faint en dashes when
nested, and faint monospace numerals for ordered lists. Native markers are styled via
`::marker` rather than hidden, because Safari drops list semantics for screen readers when they're
removed. **Task lists** use a drawn 14px square checkbox with a hairline border and no radius.
Checked boxes are filled with `--fg`, and completed items turn `--fg-muted`.

**Article foot** — hairline top rule, "← home" left in 12px mono, the post's tags right. Wraps on narrow screens.

**Footer** — hairline top, 12px mono, copyright left, `source` right. The RSS feed isn't linked visibly; readers find it via the `<link rel="alternate">` in `<head>`. Stacks on mobile.

## 5. Pages

| Route | Content |
|---|---|
| `/` | Hero (name, bio, links) + "Writing" list of every published post, newest first. |
| `/blog/[slug]` | Full article: eyebrow, title, meta row, prose body, article foot. |
| `/work` | Web resume rendered from `src/lib/resume.ts`: education, experience, projects, skills, in one column. Its print styles give a light, one-page A4 layout: header across the top, experience left, everything else right. `pnpm resume:pdf` prints that to `public/resume.pdf` (committed), which the "resume.pdf" button downloads. |
| `/rss.xml`, `/sitemap.xml`, `/robots.txt` | Generated, not designed. |

## 6. Metadata and SEO

Every page emits `<title>`, `<meta name="description">`, and a canonical URL. Post pages
additionally emit OpenGraph (`og:type=article`, title, description, published time) and
`twitter:card` tags. **This is the reason the site server-renders** — a client-rendered SPA
cannot produce correct per-post tags for crawlers and link unfurlers.

## 7. Accessibility and performance targets

- Contrast: body text is 16.1:1 (light) and 11.2:1 (dark) against its background. All muted text
  stays above 4.5:1. Verify any new token against WCAG AA before adding it.
- The theme toggle carries `aria-label`; the current nav item carries `aria-current="page"`.
- Focus states use the browser default outline — do not remove it.
- **JavaScript budget: the theme script plus Astro's `<ClientRouter />`.** No UI framework runtime
  ships to the reader; markdown is rendered to HTML on the server.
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
  The toggle's click handler is bound on `astro:page-load`, not once.
- External links and the RSS link are full navigations, as they should be.
