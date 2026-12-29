// node --test src/lib/resume-view.test.ts (pnpm test)
import assert from "node:assert/strict";
import { test } from "node:test";
import { linkText, yearOf } from "./resume-view.ts";

test("a project link says where it goes", () => {
  assert.equal(linkText("https://github.com/4nur4g/anuragpradhan.dev"), "github");
  assert.equal(linkText("https://www.github.com/4nur4g"), "github");
  assert.equal(linkText("https://spintalk.tv"), "spintalk.tv");
  assert.equal(linkText("https://www.example.com/a/b"), "example.com");
  assert.equal(linkText("not a url"), "not a url");
});

test("education prints years", () => {
  assert.equal(yearOf("Jul 2016"), "2016");
  assert.equal(yearOf("2020"), "2020");
  assert.equal(yearOf("Present"), "Present");
});
