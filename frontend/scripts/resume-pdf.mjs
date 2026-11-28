// Prints /resume to public/resume.pdf. Run `pnpm resume:pdf` after
// publishing a change to the resume, check the PDF, and commit it.
//
// The page reads the resume from the API, so the API must be running and
// API_URL (default http://localhost:8080) must point at the database with
// the version you want printed.
//
// Starts the built server (`pnpm resume:pdf` builds first) on a spare port,
// has headless Chrome print the page, and fails if it runs past one A4 page.
// Set CHROME_PATH to use a specific browser binary.

import { spawn, spawnSync } from "node:child_process";
import { existsSync, readFileSync, rmSync, statSync } from "node:fs";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const out = fileURLToPath(new URL("../public/resume.pdf", import.meta.url));
const port = 4399;
const url = `http://127.0.0.1:${port}/resume`;

function findChrome() {
  const candidates = [
    process.env.CHROME_PATH,
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/Applications/Chromium.app/Contents/MacOS/Chromium",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
  ];
  const found = candidates.find((p) => p && existsSync(p));
  if (!found) {
    throw new Error("No Chrome or Chromium found for resume.pdf. Install one or set CHROME_PATH.");
  }
  return found;
}

async function waitFor(target, timeoutMs) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      if ((await fetch(target)).ok) return;
    } catch {}
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error(`Timed out waiting for ${target}`);
}

const chrome = findChrome();
const server = spawn(process.execPath, ["dist/server/entry.mjs"], {
  cwd: root,
  env: { ...process.env, HOST: "127.0.0.1", PORT: String(port) },
  stdio: ["ignore", "ignore", "inherit"],
});

try {
  await waitFor(url, 20_000);
  rmSync(out, { force: true }); // a failed print must not leave the old PDF behind
  const result = spawnSync(
    chrome,
    [
      "--headless=new",
      "--disable-gpu",
      "--no-pdf-header-footer",
      "--virtual-time-budget=5000", // let web fonts finish loading
      `--print-to-pdf=${out}`,
      url,
    ],
    { stdio: ["ignore", "ignore", "pipe"], timeout: 60_000 },
  );
  if (result.status !== 0 || !existsSync(out) || statSync(out).size === 0) {
    throw new Error(`Chrome failed to print ${url}:\n${result.stderr?.toString() ?? ""}`);
  }
  const pages = readFileSync(out).toString("latin1").match(/\/Type\s*\/Page[^s]/g)?.length ?? 0;
  if (pages !== 1) {
    throw new Error(`resume.pdf is ${pages} pages; it should fit on one. Tighten the resume or the print styles.`);
  }
  console.log(`public/resume.pdf: 1 page, ${(statSync(out).size / 1024).toFixed(0)} KB. Check it, then commit it.`);
} finally {
  server.kill();
}
