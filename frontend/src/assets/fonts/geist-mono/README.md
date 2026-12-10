# Geist Mono

`--font-mono` for the whole site (`astro.config.mjs`). From Geist v1.9.2
(font version 1.900), the official release by Vercel:
https://github.com/vercel/geist-font/releases/tag/v1.9.2 — SIL Open Font
License 1.1, in `OFL.txt` beside these files.

Subset here rather than taken from Fontsource or Google, whose latin subset
leaves out the arrows (U+2190–2193) that the site's mono links use ("all
series →", "← home"): those would otherwise fall back to another font. Made
from `GeistMono/ttf/GeistMono-{Regular,Medium,Bold}.ttf` in the release zip
with fontTools:

    pyftsubset GeistMono-Regular.ttf --flavor=woff2 --no-hinting \
      --desubroutinize --layout-features=ccmp,locl \
      --unicodes="U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2190-2193,U+2212,U+2215,U+FEFF,U+FFFD" \
      --output-file=GeistMono-400.woff2

(Medium → 500, Bold → 700.) That is Fontsource's latin range plus the arrows,
and no stylistic sets: about 8 KB a weight.
