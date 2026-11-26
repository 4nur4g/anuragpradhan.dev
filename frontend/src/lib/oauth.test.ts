// node --test src/lib/oauth.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { destination, hiddenFields, readParams, redirectBack } from "./oauth.ts";

test("reads the request from a query string or a form alike", () => {
  const q = new URLSearchParams({
    response_type: "code",
    client_id: "https://claude.ai/oauth/claude-code-client-metadata",
    redirect_uri: "http://localhost:5000/callback",
    code_challenge: "c".repeat(43),
    code_challenge_method: "S256",
    state: "xyz",
    scope: "ignored",
  });
  const p = readParams(q);
  assert.equal(p.client_id, "https://claude.ai/oauth/claude-code-client-metadata");
  assert.equal(p.resource, "", "missing parameters are empty");
  assert.equal("scope" in p, false, "unknown parameters are dropped");

  const form = new FormData();
  for (const [k, v] of hiddenFields(p)) form.set(k, v);
  assert.deepEqual(readParams(form), p, "the hidden fields carry the request through the form");

  const long = new URLSearchParams({ state: "s".repeat(3000) });
  assert.equal(readParams(long).state, "", "oversized values are dropped");
});

test("sends the code or the error back with state and issuer", () => {
  const ok = new URL(redirectBack("https://claude.ai/api/mcp/auth_callback", { code: "bcode_1" }, "st&ate", "https://mcp.example.dev"));
  assert.equal(ok.origin + ok.pathname, "https://claude.ai/api/mcp/auth_callback");
  assert.equal(ok.searchParams.get("code"), "bcode_1");
  assert.equal(ok.searchParams.get("state"), "st&ate");
  assert.equal(ok.searchParams.get("iss"), "https://mcp.example.dev");

  const denied = new URL(redirectBack("http://localhost:5000/callback?keep=1", { error: "access_denied" }, ""));
  assert.equal(denied.searchParams.get("error"), "access_denied");
  assert.equal(denied.searchParams.get("keep"), "1", "the redirect URI's own query is kept");
  assert.equal(denied.searchParams.has("state"), false);
  assert.equal(denied.searchParams.has("code"), false);
});

test("names where the code will go", () => {
  assert.equal(destination("https://claude.ai/api/mcp/auth_callback"), "claude.ai");
  assert.equal(destination("http://localhost:5000/callback"), "an app on this computer");
  assert.equal(destination("http://127.0.0.1:5000/callback"), "an app on this computer");
});
