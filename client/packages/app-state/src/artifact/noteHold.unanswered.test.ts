// What a note holds after a save whose answer never came.
import { createClient } from "@cadenza/app-transport";
import { describe, expect, it } from "vitest";
import { noteServer } from "../test/noteServer.ts";
import { NoteHold } from "./noteHold.ts";
import { NoteWaits } from "./noteHoldState.ts";

const note = (body: string, title = "T") => ({ title, body, files: [] });

function world() {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  const hold = (at: ConstructorParameters<typeof NoteHold>[1] = {}) => new NoteHold(client, at);
  /** An editor on t_1, which has the given versions. */
  const open = async (...versions: string[]) => {
    server.note("t_1", ...versions);
    const h = hold({ artifactId: "t_1" });
    await h.open();
    return h;
  };
  return { server, client, hold, open };
}

it("a line whose save got no answer is there once, after an agent wrote under it and more was typed", async () => {
  const { server, hold } = world();
  server.note("t_1", "base");
  const h = hold({ artifactId: "t_1" });
  await h.open();
  server.state.loseAnswer = true;
  await expect(h.save(note("base\nunique"))).rejects.toThrow();
  server.idle();
  server.agentPost("t_1", "base\nunique\nagent");
  const { text } = await h.save(note("base\nunique\nlocal"));
  expect(text.body).toBe("base\nunique\nlocal\nagent");
  expect(server.text("t_1")).toBe(text.body);
});

it("a line whose save got no answer is there once, after an agent changed the line under it", async () => {
  const { server, hold } = world();
  server.note("t_1", "one\ntwo");
  const h = hold({ artifactId: "t_1" });
  await h.open();
  server.state.loseAnswer = true;
  await expect(h.save(note("one\nunique\ntwo"))).rejects.toThrow();
  server.idle();
  server.agentPost("t_1", "one\nunique\ntwo agent");
  const { text } = await h.save(note("one\nunique\ntwo"));
  expect(text.body).toBe("one\nunique\ntwo agent");
  expect(server.text("t_1")).toBe(text.body);
});

it("a line stays twice when nothing shows that the save with it arrived: the other may be somebody else's", async () => {
  const { server } = world();
  server.note("t_1", "one\ntwo");
  let away = false;
  const client = createClient({ fetch: (...args) => (away ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const h = new NoteHold(client, { artifactId: "t_1" });
  await h.open();
  away = true;
  await expect(h.save(note("one\nsame\ntwo"))).rejects.toThrow();
  away = false;
  // The agent wrote just the same first, and it says that it was the agent.
  server.agentPost("t_1", "one\nsame\ntwo");
  server.agentPost("t_1", "one\nsame\ntwo agent");
  expect((await h.save(note("one\nsame\ntwo"))).text.body).toBe("one\nsame\nsame\ntwo agent");
});

it("a line stays twice when only a version from before this editor read the note has its text", async () => {
  const { server } = world();
  server.note("t_1", "one\nsame\ntwo", "one\ntwo");
  let away = false;
  const client = createClient({ fetch: (...args) => (away ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const h = new NoteHold(client, { artifactId: "t_1" });
  await h.open();
  away = true;
  await expect(h.save(note("one\nsame\ntwo"))).rejects.toThrow();
  away = false;
  server.agentPost("t_1", "one\nsame\ntwo agent");
  expect((await h.save(note("one\nsame\ntwo"))).text.body).toBe("one\nsame\nsame\ntwo agent");
});

it("a choice goes on from what was typed last, not from an earlier save that got no answer", async () => {
  const { server, hold } = world();
  server.note("t_1", "base");
  const h = hold({ artifactId: "t_1" });
  await h.open();
  server.state.loseAnswer = true;
  await expect(h.save(note("base\none"))).rejects.toThrow();
  server.idle();
  const [id, d] = [...server.drafts][0]!;
  Object.assign(d, { body: "private", revision: d.revision + 1, live: false });
  await expect(h.save(note("base\none\ntwo"))).rejects.toBeInstanceOf(NoteWaits);
  server.drafts.delete(id);
  expect((await h.useOld(note("base\none\ntwo"))).body).toBe("base\none\ntwo");
});
