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
    {
      provider: fontProviders.google(),
      name: "Funnel Display",
      cssVariable: "--font-funnel",
      weights: [500, 600],
      subsets: ["latin"],
      fallbacks: ["ui-sans-serif", "system-ui", "sans-serif"],
    },
  ],
});
