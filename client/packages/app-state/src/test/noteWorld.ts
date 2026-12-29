// One server of notes and editors on it, for the tests of what a note holds.
import { createClient } from "@cadenza/app-transport";
import { NoteHold } from "../artifact/noteHold.ts";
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
