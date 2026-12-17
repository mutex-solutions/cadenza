import assert from "node:assert/strict";
import { test } from "node:test";
import { anchors, external, htmlTargets, prose, slug, targets } from "./links.mjs";

test("slugs match GitHub's", () => {
  assert.equal(slug("From v0.1"), "from-v01");
  assert.equal(slug("Hidden, Unpublish or Delete"), "hidden-unpublish-or-delete");
  assert.equal(slug("One port, or web and API on separate domains"), "one-port-or-web-and-api-on-separate-domains");
  const seen = new Map();
  assert.equal(slug("Steps", seen), "steps");
  assert.equal(slug("Steps", seen), "steps-1");
});

test("headings in code are not anchors", () => {
  const md = "# Title\n\n```sh\n# not a heading\n```\n\n## Use MCP as well\n";
  assert.deepEqual([...anchors(md)], ["title", "use-mcp-as-well"]);
});

test("links in code are examples, not links", () => {
  const md = "See [Pair](devices/pair.md#steps) and ![x](images/a.webp).\n\n```md\n[no](gone.md)\n```\n`[no](also.md)`";
  assert.deepEqual(targets(md), ["devices/pair.md#steps", "images/a.webp"]);
  assert.equal(prose("a `b` c"), "a  c");
});

test("external links are skipped", () => {
  assert.ok(external("https://github.com/mutex-solutions/cadenza"));
  assert.ok(external("mailto:security@mutex.solutions"));
  assert.ok(!external("../reference/cli.md"));
});

test("built pages: only links under the base path are checked", () => {
  const html =
    '<a href="/cadenza/docs/start/quickstart/">Q</a><img src="/cadenza/docs/_next/a.png"><a href="https://x.dev/cadenza/docs/">x</a><a href="/cadenza/docsx">n</a><a href="/cadenza/">l</a>';
  assert.deepEqual(htmlTargets(html, "/cadenza/docs"), ["/cadenza/docs/start/quickstart/", "/cadenza/docs/_next/a.png"]);
});
