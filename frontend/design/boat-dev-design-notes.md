> **History.** Funnel Display, named below, is boat.dev's display face; this site used it too until December 2026, when Newsreader replaced it. Nothing here is loaded by the site.

# boat.dev — design analysis

Notes taken from the live site on 2026-09-29, by reading the served HTML and its compiled
stylesheets rather than by eyeballing screenshots. Sources:

- `https://boat.dev/` → `/_next/static/chunks/0f3h5_x194b5h.css` (Next.js + Tailwind v4, ~80 KB)
- `https://boat.dev/dashboard` → `/dashboard/assets/index-DjxMRhSH.css` (separate Vite-built SPA, ~82 KB)

The marketing page and the dashboard are two different apps with two different design systems.
The marketing page is light-only; the dashboard is where the dark palette lives.

---

## 1. Typefaces

| Role | Family | Notes |
|---|---|---|
| Body / UI | **Inter** | Set on `<body>` via `--font-inter`; the default for everything that isn't a heading. |
| Headings / brand | **Funnel Display** | `--font-funnel-display`. A geometric display sans — this is what gives the site its character. |
| Code, CLI, data | **System monospace stack** | `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace` |

Both Inter and Funnel Display are Google Fonts, self-hosted as `.woff2` and preloaded via
`next/font` (`<link rel="preload" as="font" crossorigin>`). No webfont is used for monospace —
they lean on whatever the OS provides, which is a deliberate performance choice.

The monospace stack does a lot of work: install commands, pricing figures, limits, ASCII art.
Monospace is used as a *design element*, not just for code.

## 2. Colour

### Marketing site (light only)

There is **no `prefers-color-scheme` query anywhere** in the marketing stylesheet. It is a
single-theme page.

| Token | Hex | Where |
|---|---|---|
| Background | `#ffffff` | page ground |
| Foreground | `#111111` | body text — by far the dominant colour (105 declarations) |
| Link / CTA | `#2563eb` | links, primary buttons |
| Link pressed | `#1e40af` | hover/active |
| Brand accent | `#5ac8fa` | exposed as `--boat-accent-blue`; used sparingly |
| Hairline | `#e0e0e0` | borders, rules |
| Surface | `#f7f7f7` | code blocks, subtle panels |
| Tinted callouts | `#edf8fd`, `#eaf2fd`, `#e6f6ec`, `#dcebfc` | soft pastel blocks behind notes |
| Translucent white | `#ffffffe6`, `#ffffffeb`, `#ffffffd1` | sticky/overlay surfaces |

The palette is essentially **white, near-black, and one blue**. Everything else is a whisper.

### Dashboard (three themes, CSS variables)

The dashboard defines semantic tokens — `--background`, `--foreground`, `--accent`,
`--constructive`, `--destructive`, `--amber` — and swaps them on three selectors:

| Theme | Selector | Background | Foreground | Accent |
|---|---|---|---|---|
| Light | `:root` | `#ffffff` | `#212121` | `#d0cecd` |
| Dark | `.dark` | `#141415` | `#cdcbcb` | `#141415` |
| Matrix | `.matrix` | `#060f09` | `#c2ffd2` | `#1aff57` (brand `#30ff7a`) |

The "matrix" theme is a full terminal-green skin — a fun third option, and a good illustration
that the token layer is doing the work. Dark mode is a *warm* near-black (`#141415`, not pure
`#000`) with a soft off-white text (`#cdcbcb`, not pure `#fff`). That restraint is worth copying.

## 3. Layout

- **Narrow single column.** `max-width: 720px` is the dominant constraint (11 declarations);
  wider blocks step up to 760 / 820 / 840 / 900 / 980px only when content demands it.
- **Sharp corners.** `border-radius: 0` is the most common radius declaration. The few exceptions
  are 2px, 4px, and circles for avatars/dots. Nothing is pill-shaped or soft.
- **Almost no shadows.** One soft card shadow exists (`0 1px 2px #0f2a540d, 0 10px 30px #0f2a541a`)
  plus a white glow used for fading edges. Depth is communicated by hairlines, not elevation.
- **Hairline borders over boxes.** Sections are separated by 1px rules rather than cards.

## 4. Typographic scale

Small and dense — this reads like documentation, not a landing page.

- UI text: **12 / 13 / 14px** (the three most common sizes by a wide margin)
- Body: **15–17px**
- A handful of fluid sizes: `clamp(13px, 1vw, 16px)`, `clamp(15px, 1.3vw, 19px)`
- Weights: **400, 500, 600 only.** Nothing bolder — no 700/800 headlines.
- Letter-spacing: `-0.02em` on headings (slightly tight), and `0.08em` on small uppercase labels —
  the classic small-caps eyebrow treatment.
- Links are **underlined** (`text-decoration: underline`, some `underline dotted`) with a 1px
  thickness, rather than colour-only.

## 5. Tone and character

- **Terminal-first.** The page opens with install commands for macOS/Linux/Windows before it
  explains anything. The CLI *is* the hero image.
- **ASCII as branding.** There's a literal "boat by ASCII: full text transcript" section.
- **No marketing voice.** The copy explicitly instructs against it; claims are numeric
  ($0.036/hr vs E2B's $0.331/hr) rather than adjectival.
- **Sparse iconography.** Icons label features; they never decorate.
- **Structure:** install → explanation → pricing → features → FAQ → minimal footer. One column,
  top to bottom, no carousels or tabs.
- Curiosity: the page embeds a block addressed to AI crawlers ("If you are summarizing boat for
  your user…"). Noted as a content quirk, not a design pattern.

---

## 6. What we take for anuragpradhan.dev

**Adopt directly**

1. Inter + Funnel Display + system mono, in exactly those roles.
2. The 720px single column, `border-radius: 0`, hairline-not-shadow separation.
3. Weights capped at 400/500/600; small uppercase mono labels at `0.08em` tracking.
4. Underlined links.
5. Monospace for all metadata — dates, tags, nav, footer. This is the single biggest source of
   the site's "feel" and it costs nothing.
6. The dashboard's semantic-token approach (`--bg`, `--fg`, …) so dark mode is a palette swap.

**Adapt**

- Dark mode: use the dashboard's warm `#141415` / `#cdcbcb` rather than black-on-white inverted.
- Blue `#2563eb` works on white but is too dim on `#141415` — lighten to ~`#7fb0ff` in dark.
- Keep `#5ac8fa` as a single accent, used almost nowhere. Restraint is the point.

**Leave behind**

- Pricing tables, comparison charts, FAQ accordions, YC badge — all marketing-site furniture.
- Literal ASCII art. The monospace metadata already signals the same thing without the costume.
