import { NoteHold, type DraftText } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import { expect, test } from "./fixtures.ts";

const note = (body: string): DraftText => ({ title: "T", body, files: [] });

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
  const { owner, server } = cadenza;
  const other = new NoteHold(owner.client);
  await other.save(note("one\ntwo"));
  await other.keep();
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
  await expect(here.save(note("one\nunique\ntwo"))).rejects.toThrow();
  // It arrived: the other editor reads it, it is kept as a version, and the line under it changes.
  const later = new NoteHold(owner.client, at);
  expect((await later.open()).text.body).toBe("one\nunique\ntwo");
  await later.keep();
  await later.save(note("one\nunique\ntwo changed"));
  expect((await here.save(note("one\nunique\ntwo"))).text.body).toBe("one\nunique\ntwo changed");
  expect((await new NoteHold(owner.client, at).open()).text.body).toBe("one\nunique\ntwo changed");
});
