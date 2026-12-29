import { createClient } from "@cadenza/app-transport";
import { describe, expect, it } from "vitest";
import { noteServer } from "../test/noteServer.ts";
import { NoteClosed } from "./memberNote.ts";
import { isRefused } from "./saveUnsaved.ts";
import { NoteHold } from "./noteHold.ts";

const LONG = { handle: "long", name: "Long" };
const LEA = { id: "", handle: "lea", name: "Lea", server: "" };
const note = (body: string, title = "T") => ({ title, body, files: [] });

async function open(...versions: string[]) {
  return openAs(noteServer(), ...versions);
}

async function openAs(server: ReturnType<typeof noteServer>, ...versions: string[]) {
  const client = createClient({ fetch: server.fetch, showsAuthors: "always" });
  server.note("t_1", ...versions);
  const hold = new NoteHold(client, { artifactId: "t_1", member: LONG });
  await hold.open();
  return { server, client, hold };
}

describe("writing in somebody else's note", () => {
  it("saves each text as a version made from the one before, and never as a draft", async () => {
    const { server, hold } = await open("one", "two");
    await hold.save(note("two, mine"));
    await hold.save(note("two, mine again"));
    await hold.keep();
    expect(server.memberSaves()).toEqual([
      { base_version: 2, body: "two, mine", files: [] },
      { base_version: 3, body: "two, mine again", files: [] },
    ]);
    expect(server.saves()).toEqual([]);
    expect(hold.version).toBe(4);
  });

  it("goes on as the same writing after the page was closed", async () => {
    const { server, client, hold } = await open("one");
    const kept = JSON.parse(JSON.stringify(hold.snapshot(note("mine")))) as ReturnType<NoteHold["snapshot"]>;
    await NoteHold.from(client, kept).save(note("mine"));
    expect(server.versions("t_1")).toEqual(["one", "mine"]);
    expect(server.saves()).toEqual([]);
  });

  it("brings in what somebody else saved meanwhile and names them where lines met", async () => {
    const { server, hold } = await open("a\nb\nc");
    server.personPost("t_1", "a\nb\nc from Lea", LEA);
    const first = await hold.save(note("a from me\nb\nc"));
    expect(first.text.body).toBe("a from me\nb\nc from Lea");
    expect(first.strip).toBeUndefined();
    await hold.show({ text: () => note("a from me\nb\nc"), apply: () => Promise.resolve(true) });
    server.personPost("t_1", "a from Long\nb\nc from Lea");
    const out = await hold.save(note("a once more\nb\nc from Lea"));
    expect(out.strip).toMatchObject({ text: "Long changed lines you were writing. Yours were kept.", version: 4 });
    expect(out.text.body).toContain("a once more");
  });

  it("keeps the text and says the server's words while the owner writes, and saves once they stopped", async () => {
    const { server, hold } = await open("one");
    server.state.ownerWrites = true;
    const refused = await hold.save(note("mine")).catch((e: unknown) => e);
    expect(refused).toMatchObject({ message: expect.stringContaining("Long is writing in this note now") as string });
    // Not a text the server will never take: nobody is told to change it.
    expect(isRefused(refused)).toBe(false);
    server.state.ownerWrites = false;
    await hold.save(note("mine"));
    expect(server.versions("t_1")).toEqual(["one", "mine"]);
  });

  it("makes no second version of a save whose answer was lost", async () => {
    const { server, hold } = await open("one");
    server.state.loseAnswer = true;
    await expect(hold.save(note("mine"))).rejects.toThrow();
    await hold.save(note("mine"));
    expect(server.versions("t_1")).toEqual(["one", "mine"]);
  });

  it("does not undo a put back when retrying a save that already arrived", async () => {
    const { server, hold } = await open("draft");
    server.state.loseAnswer = true;
    await expect(hold.save(note("publish"))).rejects.toThrow();
    expect(server.versions("t_1")).toEqual(["draft", "publish"]);
    // The owner puts the first version back before the automatic retry.
    server.personPost("t_1", "draft");
    await hold.save(note("publish"));
    expect(server.versions("t_1")).toEqual(["draft", "publish", "draft"]);
  });

  it("merges only typing after the unanswered save when the page opens again", async () => {
    const { server, client, hold } = await open("draft\nb\nc");
    server.state.loseAnswer = true;
    await expect(hold.save(note("publish\nb\nc"))).rejects.toThrow();
    server.personPost("t_1", "draft\nb\nc");
    const next = NoteHold.from(client, hold.snapshot());
    const out = await next.refresh(note("publish\nb\nmore"));
    expect(out.text.body).toBe("draft\nb\nmore");
  });

  it("does not count the same words saved by another editor as this save", async () => {
    const { server, client, hold } = await open("draft");
    const other = new NoteHold(client, { artifactId: "t_1", member: LONG });
    await other.open();
    const retry = NoteHold.from(client, hold.sending(note("publish")));
    await other.save(note("publish"));
    server.personPost("t_1", "draft");
    await retry.save(note("publish"));
    expect(server.versions("t_1")).toEqual(["draft", "publish", "draft", "publish"]);
  });

  it("keeps a line twice when the owner wrote the same text: an invited person's save is known only by its receipt", async () => {
    const { server, hold } = await open("one\ntwo");
    server.state.down = true;
    await expect(hold.save(note("one\nsame\ntwo"))).rejects.toThrow();
    server.state.down = false;
    server.personPost("t_1", "one\nsame\ntwo");
    server.personPost("t_1", "one\nsame\ntwo changed");
    expect((await hold.save(note("one\nsame\ntwo"))).text.body).toBe("one\nsame\nsame\ntwo changed");
  });

  it("does not blame the last writer for a clash on a line they never touched", async () => {
    const { server, hold } = await open("a\nb\nc");
    server.personPost("t_1", "Lea\nb\nc", LEA);
    server.personPost("t_1", "Lea\nb\nLong");
    const result = await hold.save(note("mine\nb\nc"));
    expect(result.text.body).toBe("mine\nb\nLong");
    expect(result.strip?.text).not.toContain("Long changed lines");
    expect(result.strip).toMatchObject({ text: "Someone changed lines you were writing. Yours were kept.", version: 3 });
  });

  it("makes no note of your own from the text when it is closed to you", async () => {
    const { server, hold } = await open("one");
    server.notes.get("t_1")!.deleted = true;
    await expect(hold.save(note("mine"))).rejects.toThrow(NoteClosed);
    await expect(hold.save(note("mine"))).rejects.toThrow("Long no longer shares this with you. Your text is still here to copy.");
    expect(server.saves()).toEqual([]);
    expect(server.notes.size).toBe(1);
  });

  it.each(["open", "refresh"] as const)("treats a refused member read on %s as closed", async (how) => {
    const { server, hold } = await open("one");
    server.notes.get("t_1")!.deleted = true;
    await expect(hold[how](note("one"))).rejects.toThrow(NoteClosed);
    expect(server.saves()).toEqual([]);
  });

  it("keeps a refused save closed even when looking up the reason fails", async () => {
    let answer: { status?: number; body: unknown } = { body: { role: "view", owner: LONG, people: [], links: [], copies: [] } };
    const server = noteServer(({ method, path }) => {
      if (path === "/api/v1/version") return { body: { version: "0.4.0", features: ["share"] } };
      if (path === "/api/v1/artifacts/t_1/sharing") return answer;
      // Who may only view a note finds nothing to save there.
      if (method === "POST" && path.endsWith("/note")) return { status: 404, body: { error: { kind: "not_found", message: "not found" } } };
      return undefined;
    });
    const { hold } = await openAs(server, "one");
    const lowered = await hold.save(note("mine")).catch((e: unknown) => e);
    expect(lowered).toBeInstanceOf(NoteClosed);
    expect(lowered).toMatchObject({ viewOnly: true, message: "You can only view this. Long can let you edit it." });
    answer = { status: 503, body: { error: { kind: "unavailable", message: "busy" } } };
    const away = await hold.save(note("mine")).catch((e: unknown) => e);
    expect(away).toBeInstanceOf(NoteClosed);
    server.state.down = true;
    await expect(hold.save(note("mine"))).rejects.not.toBeInstanceOf(NoteClosed);
  });

  it("shows the title as it is, also one that is the first line", async () => {
    const { server, hold } = await open("one");
    server.notes.get("t_1")!.versions.push({ title: "First", body: "First\nmore", files: [], by: { kind: "owner" } });
    expect((await hold.refresh(note("one"))).text.title).toBe("First");
  });
});

it("tells the owner who changed the lines they were writing", async () => {
  const server = noteServer();
  server.note("t_1", "one");
  const hold = new NoteHold(createClient({ fetch: server.fetch }), { artifactId: "t_1" });
  await hold.open();
  server.personPost("t_1", "one from Lea", { ...LEA, id: "o_2" });
  expect((await hold.save(note("one from me"))).strip?.text).toBe("Lea changed lines you were writing. Yours were kept.");
});
