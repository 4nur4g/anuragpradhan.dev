// pnpm seed: fills the stack on your laptop with the sample content in this
// folder. Posts go in through the publisher (go run ./cmd/publish --env
// local); tags, series and Start here through the local API's admin routes.
// Run it again and it changes nothing. See seed/README.md.
//
//   pnpm seed              # into docker-compose's default ports
//   pnpm seed -- --force   # also overwrite sample posts you edited in the browser
//
// It refuses, before contacting anything, unless the database, the bucket
// and the API are all on this machine. It reads no env files: only the
// variables below, from the shell, with docker-compose.yml's local values as
// defaults.
import { spawnSync } from "node:child_process";
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const env = process.env;
const force = process.argv.slice(2).includes("--force");

// docker-compose.yml's ports, which LOCAL_*_PORT move (see CONTRIBUTING.md).
const dbPort = env.LOCAL_DB_PORT || "5433";
const s3Port = env.LOCAL_S3_PORT || "9090";
const apiPort = env.LOCAL_API_PORT || "8080";

const target = {
  DATABASE_URL: env.DATABASE_URL || `postgres://postgres:dev@localhost:${dbPort}/blog?sslmode=disable`,
  R2_ENDPOINT: env.R2_ENDPOINT || `http://localhost:${s3Port}`,
  R2_BUCKET: env.R2_BUCKET || "blog",
  R2_ACCESS_KEY_ID: env.R2_ACCESS_KEY_ID || "local",
  R2_SECRET_ACCESS_KEY: env.R2_SECRET_ACCESS_KEY || "local",
  API_URL: (env.API_URL || `http://localhost:${apiPort}`).replace(/\/$/, ""),
  // Local only: docker-compose.yml's and the .env.example files' token.
  ADMIN_API_TOKEN: env.ADMIN_API_TOKEN || "local-admin-api-token-0123456789abcdef",
};

// The same hosts cmd/publish --env local accepts: this machine, and
// docker-compose's service names.
const LOCAL_HOSTS = new Set(["localhost", "127.0.0.1", "[::1]", "::1", "db", "r2", "api"]);

function hostOf(raw) {
  try {
    const u = new URL(raw);
    return u.host ? u.hostname.toLowerCase() : null;
  } catch {
    return null;
  }
}

function refuseUnlessLocal() {
  const bad = ["DATABASE_URL", "R2_ENDPOINT", "API_URL"].flatMap((name) => {
    const host = hostOf(target[name]);
    if (host && LOCAL_HOSTS.has(host)) return [];
    return [`${name} points at ${host ? JSON.stringify(host) : "something that isn't a URL"}`];
  });
  if (bad.length > 0) {
    fail(
      `pnpm seed only writes to the stack on this machine, but ${bad.join(", ")}. Refusing; nothing was contacted.\n` +
        "Unset those variables to use docker-compose's local defaults.",
    );
  }
}

function fail(message) {
  console.error(`seed: ${message}`);
  process.exit(1);
}

// ── the admin API ───────────────────────────────────────────────────────────

async function api(method, path, body) {
  let res;
  try {
    res = await fetch(target.API_URL + path, {
      method,
      headers: { "X-Admin-Token": target.ADMIN_API_TOKEN, ...(body ? { "Content-Type": "application/json" } : {}) },
      body: body ? JSON.stringify(body) : undefined,
    });
  } catch (err) {
    fail(`can't reach the API at ${target.API_URL} (${err.cause?.code || err.message}). Start the stack first: see CONTRIBUTING.md.`);
  }
  const text = await res.text();
  const data = text ? JSON.parse(text) : null;
  return { status: res.status, data };
}

async function must(method, path, body) {
  const res = await api(method, path, body);
  if (res.status >= 300) fail(`${method} ${path}: ${res.status} ${JSON.stringify(res.data)}`);
  if (res.data?.warning) console.log(`          (${res.data.warning})`);
  return res.data;
}

let changes = 0;
const say = (verb, what, name) => {
  if (verb !== "unchanged") changes++;
  console.log(`${verb.padEnd(9)} ${what.padEnd(11)} ${name}`);
};

async function checkAPI() {
  const health = await api("GET", "/healthz");
  if (health.status !== 200) fail(`the API at ${target.API_URL} answered /healthz with ${health.status}`);
  // The admin routes answer 404 to a wrong token, so they don't advertise themselves.
  const tags = await api("GET", "/admin/api/tags");
  if (tags.status === 404) {
    fail(
      `the API at ${target.API_URL} refused the admin token. Give it ADMIN_API_TOKEN=${target.ADMIN_API_TOKEN} ` +
        "(docker-compose.yml and backend/.env.example do), or set ADMIN_API_TOKEN here to the one it has.",
    );
  }
}

// ── steps ───────────────────────────────────────────────────────────────────

const curation = JSON.parse(readFileSync(join(here, "curation.json"), "utf8"));

// Tags first: a post can only be given a tag that's on the list.
async function seedTags() {
  let { revision, tags } = await must("GET", "/admin/api/tags");
  for (const want of curation.tags) {
    const have = tags.find((t) => t.slug === want.slug);
    if (have && have.label === want.label && have.description === want.description) {
      say("unchanged", "tag", want.slug);
      continue;
    }
    ({ revision } = await must("PUT", `/admin/api/tags/${want.slug}`, { label: want.label, description: want.description, revision }));
    say(have ? "updated" : "created", "tag", want.slug);
  }
}

function seedPosts() {
  const dir = join(here, "posts");
  const files = readdirSync(dir)
    .filter((f) => f.endsWith(".md"))
    .sort()
    .map((f) => join(dir, f));
  const childEnv = { ...env };
  // Settings the publisher doesn't need and would check or act on.
  for (const k of ["MCP_PORT", "MCP_URL", "ADMIN_API_TOKEN", "CF_ZONE_ID", "CF_PURGE_TOKEN", "BROWSER_URL"]) delete childEnv[k];
  for (const k of ["DATABASE_URL", "R2_ENDPOINT", "R2_BUCKET", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"]) childEnv[k] = target[k];
  const args = ["run", "./cmd/publish", "--env", "local", ...(force ? ["--force"] : []), ...files];
  const run = spawnSync("go", args, { cwd: join(here, "..", "backend"), env: childEnv, encoding: "utf8", stdio: ["ignore", "pipe", "inherit"] });
  if (run.error) fail(`can't run go (${run.error.code || run.error.message}); the publisher needs Go: see CONTRIBUTING.md`);
  process.stdout.write(run.stdout);
  changes += (run.stdout.match(/^published /gm) || []).length;
  if (run.status !== 0) {
    fail(
      "the publisher failed (above). A sample post you edited in the browser is kept unless you run `pnpm seed -- --force`; " +
        "`docker compose down -v` starts from nothing.",
    );
  }
}

async function seedSeries() {
  const all = await must("GET", "/admin/api/series");
  for (const [i, want] of curation.series.entries()) {
    const position = i + 1;
    const have = all.find((s) => s.slug === want.slug);
    const same =
      have &&
      have.title === want.title &&
      have.description === want.description &&
      have.position === position &&
      have.posts.map((p) => p.slug).join(" ") === want.posts.join(" ");
    if (same) {
      say("unchanged", "series", want.slug);
      continue;
    }
    // Revision as it is now (0 creates), read just before the change.
    await must("PUT", `/admin/api/series/${want.slug}`, {
      revision: have ? have.revision : 0,
      title: want.title,
      description: want.description,
      position,
      posts: want.posts,
      move: true,
    });
    say(have ? "updated" : "created", "series", want.slug);
  }
}

async function seedStartHere() {
  const { revision, posts } = await must("GET", "/admin/api/start-here");
  if (posts.map((p) => p.slug).join(" ") === curation.start_here.join(" ")) {
    say("unchanged", "start here", `${posts.length} posts`);
    return;
  }
  await must("PUT", "/admin/api/start-here", { revision, posts: curation.start_here });
  say("updated", "start here", `${curation.start_here.length} posts`);
}

refuseUnlessLocal();
console.log(`seed: database ${hostOf(target.DATABASE_URL)}:${new URL(target.DATABASE_URL).port}, bucket ${target.R2_ENDPOINT}, API ${target.API_URL}`);
await checkAPI();
await seedTags();
seedPosts();
await seedSeries();
await seedStartHere();
console.log(changes === 0 ? "seed: nothing to change; the sample content is already there." : `seed: ${changes} change(s).`);
