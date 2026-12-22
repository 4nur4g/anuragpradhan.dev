# Third-party notices

Parts of this repository were made by others and keep their own licences.

## Fonts (SIL Open Font License 1.1)

Each font file has its licence beside it.

| Font | Files | Licence |
|---|---|---|
| Newsreader | `backend/internal/og/fonts/Newsreader72pt-SemiBold.ttf` | `backend/internal/og/fonts/OFL-Newsreader.txt` |
| Inter | `backend/internal/og/fonts/Inter-Regular.ttf` | `backend/internal/og/fonts/OFL-Inter.txt` |
| Geist Mono | `backend/internal/og/fonts/GeistMono-SemiBold.ttf` | `backend/internal/og/fonts/OFL-GeistMono.txt` |
| Geist Mono (subset) | `frontend/src/assets/fonts/geist-mono/GeistMono-{400,500,700}.woff2` | `frontend/src/assets/fonts/geist-mono/OFL.txt` |

The site's Inter and Newsreader web fonts aren't in the repository: Astro downloads them from
Google Fonts and Fontsource at build time. Excalidraw's fonts are copied out of the
`@excalidraw/excalidraw` package at build time, into `frontend/public/excalidraw/`, which git
ignores.

## Tabler Icons (MIT)

The icon paths in `frontend/src/components/ContactIcon.astro` (mail, brand-github,
brand-linkedin, brand-x) are copied unchanged from
[Tabler Icons](https://github.com/tabler/tabler-icons) v3.49.0.

```
MIT License

Copyright (c) 2020-2026 Paweł Kuna

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## IIT Roorkee emblem (not licensed to you)

`frontend/public/logos/iit-roorkee.svg` is the emblem of the Indian Institute of Technology
Roorkee, the trademark and property of IIT Roorkee. It is covered neither by this repository's
MIT licence nor by [CONTENT-LICENSE.md](./CONTENT-LICENSE.md). It is here only to identify the
institution beside the owner's own education entry on /resume. Source:
<https://upload.wikimedia.org/wikipedia/en/2/2d/Indian_Institute_of_Technology_Roorkee_Logo.svg>,
with the editor's metadata stripped and the paths minified (svgo); the artwork is unchanged.
