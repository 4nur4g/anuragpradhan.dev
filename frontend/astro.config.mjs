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
      // "true" on a copy that isn't production, such as the beta: every
      // response says noindex and robots.txt disallows everything
      // (src/lib/noindex.ts). Only "true" or "false"; unset is false.
      NON_PRODUCTION: envField.boolean({ context: "server", access: "secret", default: false }),
      // Cloudflare Access in front of this copy (the beta): the team domain
      // (https://<team>.cloudflareaccess.com) and the application's audience
      // tag. With both, every request but /healthz must carry a token Access
      // signed (src/lib/access.ts). With only one, every request is refused.
      CF_ACCESS_TEAM_DOMAIN: envField.string({ context: "server", access: "secret", optional: true }),
      CF_ACCESS_AUD: envField.string({ context: "server", access: "secret", optional: true }),
    },
  },

  // Every internal link is prefetched on hover, so the next page is usually
  // in memory before the click lands.
  prefetch: { prefetchAll: true, defaultStrategy: "hover" },

  // Self-hosted at build time, with metric-matched fallbacks to avoid layout shift.
  fonts: [
    // Geist (Vercel, OFL), the sans of the site's one family: everything
    // that isn't a headline, a label or code. It prints resume.pdf too:
    // Chrome embeds this variable face as unnamed Type 3 glyphs, as it did
    // a static copy we used to load for print, and of the two only this one
    // gives macOS PDFKit whole words back when it reads the text out.
    {
      provider: fontProviders.google(),
      name: "Geist",
      cssVariable: "--font-geist",
      weights: [400, 500, 600],
      // Upright only, as rare <em> gets a synthesized slant.
      styles: ["normal"],
      subsets: ["latin"],
      fallbacks: ["ui-sans-serif", "system-ui", "sans-serif"],
    },
    // Geist Serif for headlines. It's drawn in one weight, 400, so headings
    // stand out by size; global.css keeps browsers from faking a bold.
    {
      provider: fontProviders.fontsource(),
      name: "Geist Serif",
      cssVariable: "--font-geist-serif",
      weights: [400],
      styles: ["normal"],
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
  ],
});
