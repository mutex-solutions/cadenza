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
