// @ts-check
import node from "@astrojs/node";
import { defineConfig, envField, fontProviders } from "astro/config";

/**
 * Bundle every server dependency into dist/ at build time, so the production
 * image ships dist/ alone: no node_modules, none of Astro's build toolchain.
 * Build only: in the dev server, bundling everything pushes CommonJS packages
 * through Vite's ESM pipeline and fails with "require is not defined".
 * @returns {import("astro").AstroIntegration}
 */
function bundleServerDependencies() {
  return {
    name: "bundle-server-dependencies",
    hooks: {
      "astro:config:setup": ({ command, updateConfig }) => {
        if (command === "build") updateConfig({ vite: { ssr: { noExternal: true } } });
      },
    },
  };
}

export default defineConfig({
  output: "server",
  adapter: node({ mode: "standalone" }),

  integrations: [bundleServerDependencies()],

  // Old addresses: the resume lived at /work, and /about was /journey.
  redirects: { "/work": "/resume", "/journey": "/about" },

  // Railway ends TLS and forwards plain HTTP. Astro trusts X-Forwarded-Proto
  // and -Host only for these hosts, and without that it sees
  // http://anuragpradhan.dev, so the origin check (CSRF protection, on by
  // default) rejects every form POST from https://: login, logout, uploads.
  security: {
    allowedDomains: [
      { hostname: "anuragpradhan.dev", protocol: "https" },
      { hostname: "test.anuragpradhan.dev", protocol: "https" },
    ],
  },

  // No dev toolbar: it isn't needed here and only ever appeared in `astro dev`.
  devToolbar: { enabled: false },

  // All are read when the server starts, not baked in at build time: on
  // Railway they only exist at runtime.
  env: {
    schema: {
      API_URL: envField.string({ context: "server", access: "secret", default: "http://localhost:8080" }),
      SITE_URL: envField.string({ context: "server", access: "secret", default: "http://localhost:4321" }),
      CF_BEACON_TOKEN: envField.string({ context: "server", access: "secret", optional: true }),
      // The editor (src/lib/admin.ts). Unless all four are set, /login and
      // /admin don't exist.
      ADMIN_USERNAME: envField.string({ context: "server", access: "secret", optional: true }),
      ADMIN_PASSWORD_HASH: envField.string({ context: "server", access: "secret", optional: true }),
      SESSION_SECRET: envField.string({ context: "server", access: "secret", optional: true, min: 32 }),
      ADMIN_API_TOKEN: envField.string({ context: "server", access: "secret", optional: true, min: 32 }),
    },
  },

  // Every internal link is prefetched on hover, so the next page is usually
  // in memory before the click lands.
  prefetch: { prefetchAll: true, defaultStrategy: "hover" },

  // Self-hosted at build time, with metric-matched fallbacks to avoid layout shift.
  fonts: [
    {
      provider: fontProviders.google(),
      name: "Inter",
      cssVariable: "--font-inter",
      weights: [400, 500, 600],
      // Upright only: the provider otherwise adds three italic files (~150 KB)
      // that every page preloads. Rare <em> gets a synthesized slant.
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["ui-sans-serif", "system-ui", "sans-serif"],
    },
    // Fontsource, not Google: it serves each weight as its own static file
    // (~23 KB), where Google sends one ~58 KB variable file for both. Only
    // 500 is preloaded (Base.astro); 600 sets the prose's h2 and h3, which
    // sit below the title, so it loads with the page.
    {
      provider: fontProviders.fontsource(),
      name: "Newsreader",
      cssVariable: "--font-newsreader",
      weights: [500, 600],
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["Georgia", "ui-serif", "serif"],
    },
    // The standfirst's italic: one face, not preloaded, so only pages with a
    // standfirst (posts, series, tags) download it.
    {
      provider: fontProviders.fontsource(),
      name: "Newsreader",
      cssVariable: "--font-newsreader-italic",
      weights: [400],
      styles: ["italic"],
      subsets: ["latin"],
      fallbacks: ["Georgia", "ui-serif", "serif"],
    },
    // Geist Mono (Vercel, OFL) for every monospaced line: dates, labels,
    // the wordmark, code. One face on every system, where the stack it
    // replaces was SF Mono, Consolas or Liberation Mono by platform. Our own
    // subset of the official release, ~8 KB a weight, since the Fontsource
    // and Google files leave out the arrows the mono links use (see the
    // README beside the files). 400 and 500 (the wordmark) are preloaded,
    // since every page's header and labels use them; 700 is the syntax
    // highlighter's bold, fetched only by code that has it.
    {
      provider: fontProviders.local(),
      name: "Geist Mono",
      cssVariable: "--font-geist-mono",
      fallbacks: ["ui-monospace", "SFMono-Regular", "Menlo", "Monaco", "Consolas", "Liberation Mono", "Courier New", "monospace"],
      options: {
        variants: [
          { weight: 400, style: "normal", src: ["./src/assets/fonts/geist-mono/GeistMono-400.woff2"] },
          { weight: 500, style: "normal", src: ["./src/assets/fonts/geist-mono/GeistMono-500.woff2"] },
          { weight: 700, style: "normal", src: ["./src/assets/fonts/geist-mono/GeistMono-700.woff2"] },
        ],
      },
    },
    // Inter again, as static per-weight files, for the printed resume only
    // (global.css, @media print). Chrome's PDF writer can't subset a
    // variable font, so the variable Inter above goes into resume.pdf as
    // unnamed Type 3 glyph drawings; static files embed as named TrueType
    // fonts, which PDF readers and resume parsers handle better. Loaded on
    // /resume alone (Base.astro's printFont), so screens never fetch it.
    {
      provider: fontProviders.fontsource(),
      name: "Inter",
      cssVariable: "--font-inter-print",
      weights: [400, 500, 600],
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["ui-sans-serif", "system-ui", "sans-serif"],
    },
  ],
});
