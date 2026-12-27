// A partial history still identifies the version the draft was made from.
import { createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { expect, it } from "vitest";
import { DraftHold } from "./drafts.ts";

it("opens and checks just the latest canvas version without renumbering it", async () => {
  let seq = 30;
  const f = fakeFetch({
    "GET /api/v1/drafts": () => ({ body: { drafts: [], revisions: true } }),
    "GET /api/v1/threads/t": () => ({ body: { thread: { title: "T" }, posts: [{ seq, summary: `v${seq}` }] } }),
  });
  const h = new DraftHold(createClient({ fetch: f.fetch }), "t");
  const opened = await h.open();
  seq++;
  const changed = await h.look(() => ({ text: opened.text, written: false }));
  expect(changed?.text.body).toBe("v31");
  expect(f.calls.slice(1).map((c) => c.url)).toEqual(Array(2).fill("/api/v1/threads/t?view=latest"));
  expect(opened.version).toBe(30);
});
