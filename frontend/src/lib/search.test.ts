import assert from "node:assert/strict";
import { test } from "node:test";
import { search, type Entry } from "./search.ts";

const entries: Entry[] = [
  { kind: "post", title: "A queue for browsers that AI agents use", href: "/a", text: "Debugging" },
  { kind: "post", title: "Reviewing an AI's notes", href: "/b", text: "agent comments" },
  { kind: "topic", title: "AI agents", href: "/c" },
  { kind: "page", title: "Résumé", href: "/d" },
];
const hrefs = (q: string) => search(entries, q).map((e) => e.href);

test("every word has to match, titles before the rest", () => {
  assert.deepEqual(hrefs("ai agents"), ["/c", "/a"]);
  assert.deepEqual(hrefs("agent"), ["/a", "/c", "/b"]);
  assert.deepEqual(hrefs("queue debug"), ["/a"]);
  assert.deepEqual(hrefs("queue zebra"), []);
});

test("case, accents and apostrophes don't matter", () => {
  assert.deepEqual(hrefs("RESUME"), ["/d"]);
  assert.deepEqual(hrefs("ais"), ["/b"]);
  assert.deepEqual(hrefs("ai's"), ["/b"]);
});

test("nothing typed finds nothing", () => assert.deepEqual(hrefs("  "), []));
