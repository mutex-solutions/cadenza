// The app killed between hearing of another device's text and showing it, against the rules of the real hold.
import { createClient } from "@cadenza/app-transport";
import { mergeNote, NoteHold, type DraftText, type NoteHoldState } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { expect, it } from "vitest";
import { memoryDisk } from "../../test/noteDisk";
import { NoteSession, type SessionDeps } from "./session";
import { NoteStore, type NoteRecord } from "./store";

const T = (body: string): DraftText => ({ title: "T", body, files: [] });
const settle = async () => {
  for (let i = 0; i < 10; i++) await new Promise((r) => setTimeout(r, 0));
};

function phone(client: ReturnType<typeof createClient>, disk: ReturnType<typeof memoryDisk>, hold: NoteHold, record?: NoteRecord) {
  const editor = { text: record?.text ?? T(""), stuck: false };
  const never = new Promise<boolean>(() => undefined);
  const deps: SessionDeps = {
    store: new NoteStore(disk),
    key: "n1",
    link: hold,
    record,
    resumed: !!record,
    apply: (next, from) => {
      if (editor.stuck) return never;
      if (JSON.stringify(editor.text) !== JSON.stringify(from)) return Promise.resolve(false);
      editor.text = next;
      return Promise.resolve(true);
    },
    merge: mergeNote,
    away: () => false,
    errorText: String,
    now: () => 1,
    setTimer: () => 0,
    clearTimer: () => undefined,
    onChange: () => undefined,
  };
  return { editor, session: new NoteSession(deps) };
}

for (const kept of [false, true])
  it(`a note ${kept ? "with" : "without"} a version: the other device's line stays when the app is killed before it is shown`, async () => {
    const server = noteServer();
    const client = createClient({ fetch: server.fetch });
    const other = new NoteHold(client);
    await other.open();
    await other.save(T("one\ntwo\nthree"));
    if (kept) await other.keep();
    const at = kept ? { artifactId: other.artifactId } : { draftId: other.draftId };

    const disk = memoryDisk();
    const first = phone(client, disk, new NoteHold(client, at));
    await first.session.start();
    first.editor.text = first.session.state.text;
    await other.save(T("one\ntwo\nthree from the laptop"));
    // The editor has not taken the text yet when the person types and the app goes to the background.
    first.editor.stuck = true;
    first.session.changed();
    await settle();
    first.session.typed(T("one from the phone\ntwo\nthree"));
    void first.session.flush();
    await settle();

    // Killed here. The app opens again from its file.
    const record = JSON.parse(disk.files.get("n1.json") ?? "null") as NoteRecord;
    expect(record.text.body).toBe("one from the phone\ntwo\nthree");
    const again = phone(client, disk, NoteHold.from(client, record.state as NoteHoldState), record);
    await again.session.start();
    await settle();
    const now = [...server.drafts.values()].map((d) => d.body);
    const versions = [...server.notes.keys()].flatMap((id) => server.versions(id));
    expect([...now, ...versions].join("\n---\n")).toContain("three from the laptop");
    expect(now).toEqual(["one from the phone\ntwo\nthree from the laptop"]);
  });
