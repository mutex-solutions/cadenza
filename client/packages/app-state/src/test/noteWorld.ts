// One server of notes and editors on it, for the tests of what a note holds.
import { createClient } from "@cadenza/app-transport";
import type { DraftText } from "../artifact/draftTexts.ts";
import { NoteHold } from "../artifact/noteHold.ts";
import { expect } from "vitest";
import { noteServer } from "./noteServer.ts";

export const note = (body: string, title = "T") => ({ title, body, files: [] });

export function world() {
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

/** Two devices on t_1, which has `start` as its version: a, whose connection can end, and b. */
export async function twoDevices(start: DraftText) {
  const { server, hold } = world();
  server.note("t_1", start.body);
  const { versions } = server.notes.get("t_1")!;
  versions[0]!.files = start.files;
  const net = { away: false };
  const client = createClient({
    fetch: (...args) => (net.away ? Promise.reject(new TypeError("network")) : server.fetch(...args)),
  });
  const a = new NoteHold(client, { artifactId: "t_1" });
  const b = hold({ artifactId: "t_1" });
  await a.open();
  await b.open();
  /** a saves without an answer; arrives: the server has it all the same. */
  const lost = async (text: DraftText, arrives = false) => {
    if (arrives) server.state.loseAnswer = true;
    else net.away = true;
    await expect(a.save(text)).rejects.toThrow();
    net.away = false;
  };
  return { server, client, a, b, lost, versions };
}
