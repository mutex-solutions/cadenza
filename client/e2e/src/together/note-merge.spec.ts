import { NoteHold, type DraftText } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import type { Cadenza } from "../fixtures.ts";
import { expect, test } from "./fixtures.ts";

const note = (body: string): DraftText => ({ title: "T", body, files: [] });

/** A note with this text, and an editor on it whose first save arrives without an answer. before: what happens to its draft first. */
async function firstAnswerLost({ owner, server }: Cadenza, body: string, before?: (draftId: string) => Promise<void>) {
  const other = new NoteHold(owner.client);
  await other.save(note(body));
  await other.keep();
  await before?.(other.draftId ?? "");
  const at = { artifactId: other.artifactId };
  let lost = false;
  const client = createClient({
    baseUrl: server.url,
    token: () => owner.token,
    fetch: async (input, init) => {
      const answer = await fetch(input, init);
      if (init?.method !== "POST" || lost) return answer;
      lost = true;
      throw new TypeError("network");
    },
  });
  const here = new NoteHold(client, at);
  await here.open();
  return { at, here };
}

test("typing through two refused saves keeps a line moved by the retry", async ({ cadenza }) => {
  const { owner, server } = cadenza;
  const other = new NoteHold(owner.client);
  await other.save(note("a\nb"));
  await other.keep();
  const at = { artifactId: other.artifactId };
  // Between reading the refusal and retrying, the other editor puts b back.
  let saves = 0;
  const client = createClient({
    baseUrl: server.url,
    token: () => owner.token,
    fetch: async (input, init) => {
      if (init?.method === "POST" && ++saves === 2) await other.save(note("x\nb"));
      return fetch(input, init);
    },
  });
  const here = new NoteHold(client, at);
  await here.open();
  await other.save(note("x"));
  const sent = await here.save(note("a\nb\nword"));
  expect(sent.text.body).toBe("x\nword\nb");
  // The first line changed in the editor while the save was in flight.
  let page = note("edited\nb\nword");
  await here.show({
    text: () => page,
    apply: (next) => {
      page = next;
      return Promise.resolve(true);
    },
  });
  await here.save(page);
  const reopened = await new NoteHold(owner.client, at).open();
  expect(reopened.text.body).toBe("edited\nword\nb");
});

test("a line whose save got no answer is there once, after the line under it was changed elsewhere", async ({ cadenza }) => {
  const { owner } = cadenza;
  const { at, here } = await firstAnswerLost(cadenza, "one\ntwo");
  await expect(here.save(note("one\nunique\ntwo"))).rejects.toThrow();
  // It arrived: the other editor reads it, it is kept as a version, and the line under it changes.
  const later = new NoteHold(owner.client, at);
  expect((await later.open()).text.body).toBe("one\nunique\ntwo");
  await later.keep();
  await later.save(note("one\nunique\ntwo changed"));
  expect((await here.save(note("one\nunique\ntwo"))).text.body).toBe("one\nunique\ntwo changed");
  expect((await new NoteHold(owner.client, at).open()).text.body).toBe("one\nunique\ntwo changed");
});

test("a line changed next to one whose save got no answer stays changed", async ({ cadenza }) => {
  const { owner } = cadenza;
  const { at, here } = await firstAnswerLost(cadenza, "one\ntwo\nthree");
  await expect(here.save(note("one\nTWO\nthree"))).rejects.toThrow();
  const later = new NoteHold(owner.client, at);
  await later.open();
  await later.keep();
  await later.save(note("one\nTWO\nthree changed"));
  const out = await here.save(note("one\nTWO\nthree"));
  expect(out.text.body).toBe("one\nTWO\nthree changed");
  expect(out.strip).toBeUndefined();
  expect((await new NoteHold(owner.client, at).open()).text.body).toBe("one\nTWO\nthree changed");
});

test("a line of a draft that a save without an answer began is there once", async ({ cadenza }) => {
  const { owner } = cadenza;
  // Published by an older app, the note has a version and no draft.
  const { at, here } = await firstAnswerLost(cadenza, "one\ntwo", async (id) => {
    const { revision } = await owner.client.call("draft", { params: { id } });
    await owner.client.call("draft-publish", { params: { id }, query: { revision } });
  });
  await expect(here.save(note("one\nunique\ntwo"))).rejects.toThrow();
  const later = new NoteHold(owner.client, at);
  await later.open();
  await later.save(note("one\nunique\ntwo changed"));
  expect((await here.save(note("one\nunique\ntwo"))).text.body).toBe("one\nunique\ntwo changed");
});
