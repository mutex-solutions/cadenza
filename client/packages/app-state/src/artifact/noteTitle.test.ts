import { createClient } from "@cadenza/app-transport";
import { describe, expect, it } from "vitest";
import { CODEX, noteServer } from "../test/noteServer.ts";
import { NoteHold } from "./noteHold.ts";
import { namedByItsText, noteName } from "./noteTitle.ts";

const note = (body: string, title: string) => ({ title, body, files: [] });

function world() {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  return { server, hold: (at: ConstructorParameters<typeof NoteHold>[1] = {}) => new NoteHold(client, at) };
}

describe("a note without a title", () => {
  it("opens without one: the name the server took from its first line is not shown as a title", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("## Aaa first line\nmore", ""));
    await h.keep();
    expect(server.notes.get("t_1")?.versions[0]?.title).toBe("Aaa first line");
    const elsewhere = hold({ artifactId: "t_1" });
    expect((await elsewhere.open()).text).toEqual(note("## Aaa first line\nmore", ""));
  });

  it("gets none from an agent's version that kept the borrowed name", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("milk\neggs", ""));
    await h.keep();
    server.agentPost("t_1", "bread\nmilk\neggs");
    expect((await h.refresh(note("milk\neggs", ""))).text).toEqual(note("bread\nmilk\neggs", ""));
  });

  it("keeps a title that is really its own, also one that says the same as the first line", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("Plan\nmore", "Plan"));
    await h.keep();
    server.agentPost("t_1", "Plan\nmore\nagent");
    expect((await h.refresh(note("Plan\nmore", "Plan"))).text.title).toBe("Plan");
    server.note("t_2", "text");
    expect((await hold({ artifactId: "t_2" }).open()).text.title).toBe("T");
  });
});

describe("a title that is also the first line", () => {
  /** The note "Plan" with the first line "Plan", written elsewhere and open here. */
  const both = async (untold: boolean) => {
    const { server, hold } = world();
    server.state.untold = untold;
    const elsewhere = hold();
    await elsewhere.save(note("Plan\nmilk", "Plan"));
    await elsewhere.keep();
    const here = hold({ artifactId: "t_1" });
    return { server, elsewhere, here, text: (await here.open()).text };
  };

  it("stays when the owner deletes that line on another device, also with a server that doesn't say who wrote it", async () => {
    const { server, elsewhere, here, text } = await both(true);
    expect(text).toEqual(note("Plan\nmilk", ""));
    await elsewhere.save(note("milk", "Plan"));
    await elsewhere.keep();
    const out = await here.refresh(text);
    expect(out.text).toEqual(note("milk", "Plan"));
    await here.save({ ...out.text, body: "milk\neggs" });
    expect([...server.drafts.values()][0]).toMatchObject({ title: "Plan", body: "milk\neggs" });
  });

  it.each([
    ["an agent", CODEX, undefined],
    ["an invited person", { kind: "person" }, { id: "o_eve", handle: "eve", name: "Eve", server: "" }],
  ] as const)("stays when %s deletes that line", async (_, by, author) => {
    const { server, here, text } = await both(false);
    server.agentPost("t_1", "milk", by, author);
    const out = await here.refresh(text);
    expect(out.text).toEqual(note("milk", "Plan"));
    await here.save({ ...out.text, body: "milk\neggs" });
    expect([...server.drafts.values()][0]).toMatchObject({ title: "Plan", body: "milk\neggs" });
  });

  it("is none when the server took it from the text, also once an agent deleted the line", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("Plan\nmilk", ""));
    await h.keep();
    server.agentPost("t_1", "milk");
    expect((await hold({ artifactId: "t_1" }).open()).text).toEqual(note("milk", ""));
  });
});

describe("a name taken from the text", () => {
  const canvas = (title: string, titled?: boolean, kind = "canvas") => ({ thread: { kind, title }, titled });

  it.each([
    ["the first line", "Shopping", "Shopping\nmilk", true],
    ["a heading under empty lines", "Aaa first", "\n\n## Aaa first\nmore", true],
    ["a line longer than a title may be", "a".repeat(200), "a".repeat(230), true],
    ["a title of its own", "Plan", "Shopping\nmilk", false],
    ["no text at all", "photo.png", "", false],
    ["no text and no name", "", "", false],
    ["a name kept letter by letter, with its accent apart", "Cafe\u0301", "Caf\u00e9\nmilk", true],
  ])("is known by its words: %s", (_, title, summary, is) => {
    expect(namedByItsText(canvas(title), { summary })).toBe(is);
    expect(namedByItsText(canvas(title, false), { summary })).toBe(is);
  });

  it("is none when somebody wrote it, nor on anything but a note", () => {
    expect(namedByItsText(canvas("Plan", true), { summary: "Plan\nmore" })).toBe(false);
    expect(namedByItsText(canvas("Plan", undefined, "page"), { summary: "Plan" })).toBe(false);
    expect(namedByItsText(canvas("Plan"), undefined)).toBe(false);
  });
});

describe("what a note is called while it is written", () => {
  it.each([
    ["Plan\nfirst words", "Plan"],
    ["# Plan\nfirst words", "# Plan"],
    ["\nPlan\nfirst words", "Plan"],
    ["  \n\n## Plan\nfirst words", "Plan"],
    ["\n", ""],
  ])("%j is %j", (text, name) => expect(noteName(text.split("\n"))).toBe(name));

  it("reads no further than the line that names it", () => {
    let read = 0;
    function* lines() {
      for (const line of ["", "Plan", "more"]) {
        read++;
        yield line;
      }
    }
    expect([noteName(lines()), read]).toEqual(["Plan", 2]);
  });
});
