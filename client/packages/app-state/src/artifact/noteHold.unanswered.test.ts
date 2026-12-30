// What a note holds after a save whose answer never came.
import { createClient } from "@cadenza/app-transport";
import { expect, it } from "vitest";
import { note, world } from "../test/noteWorld.ts";
import { NoteHold } from "./noteHold.ts";
import { NoteWaits } from "./noteHoldState.ts";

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

/** An editor on t_1 whose save of `mine` arrived without an answer. */
async function lostAnswer(base: string, mine: string, title?: string) {
  const { server, hold } = world();
  server.note("t_1", base);
  const h = hold({ artifactId: "t_1" });
  await h.open();
  server.state.loseAnswer = true;
  await expect(h.save(note(mine, title))).rejects.toThrow();
  return { server, hold, h };
}

it.each([
  ["changed", "one\nTWO\nthree", "one\nTWO\nthree agent"],
  ["took out", "one\nthree", "one\nthree agent"],
])("a line an agent changed next to one that a save without an answer %s stays changed", async (_, mine, theirs) => {
  const { server, h } = await lostAnswer("one\ntwo\nthree", mine);
  server.idle();
  server.agentPost("t_1", theirs);
  const out = await h.save(note(mine));
  expect(out.text.body).toBe(theirs);
  expect(out.strip).toBeUndefined();
  expect(server.text("t_1")).toBe(theirs);
});

it("what was typed after a save without an answer is merged with what was made from that save", async () => {
  const { server, h } = await lostAnswer("one\ntwo\nthree", "one\nTWO\nthree");
  server.idle();
  server.agentPost("t_1", "one\nTWO\nthree agent");
  expect((await h.save(note("one mine\nTWO\nthree"))).text.body).toBe("one mine\nTWO\nthree agent");
});

it("a line whose save got no answer is there once, after the line above it was changed here", async () => {
  const { server, h } = await lostAnswer("one\ntwo", "one\nnew\ntwo");
  server.idle();
  server.agentPost("t_1", "one\nnew\ntwo agent");
  expect((await h.save(note("one!\nnew\ntwo"))).text.body).toBe("one!\nnew\ntwo agent");
});

it("a line both changed after a save without an answer stays as it is here, and that is said", async () => {
  const { server, h } = await lostAnswer("one\ntwo\nthree", "one\nTWO\nthree");
  server.idle();
  server.agentPost("t_1", "one\nTWO agent\nthree");
  const out = await h.save(note("one\nTWO mine\nthree"));
  expect(out.text.body).toBe("one\nTWO mine\nthree");
  expect(out.strip).toMatchObject({ version: 3 });
});

it.each([
  ["a word from another line", "do ship\nnot ready", "do not ship\nnot ready"],
  ["a repeated word", "go", "go go"],
  ["another copy of a line", "go\nstop", "go\nstop\ngo"],
  ["the same words in different instructions", "ship later\ntest now", "ship now\ntest later"],
  ["two instructions in another order", "lock\nleave", "leave\nlock"],
])("shows the version that still has my change when an agent puts back the original: %s", async (_, base, mine) => {
  const { server, h } = await lostAnswer(base, mine);
  server.idle();
  server.agentPost("t_1", base);
  const out = await h.save(note(mine));
  expect(out.strip).toMatchObject({ version: 2, action: "Show version 2" });
  expect(out.text.body).toBe(base);
});

it.each([
  ["a move past two lines", "pack\nleave\nlock", "lock\npack\nleave", "leave\nlock\npack", true],
  ["a leading deletion", "wait\nship", "ship", "wait\nship", true],
  ["the first copy changed", "first\ngo\nsecond", "first\ngo\nsecond\ngo", "first\nstop\nsecond\ngo", false],
  ["a neighbour moved", "a\nb\nc", "a\nx\nb\nc", "b\na\nx\nc", false],
  ["an insertion reversed against both neighbours", "a\nb\nc", "a\nx\nb\nc", "b\nx\na\nc", true],
  ["an insertion moved past its section", "a\nb\nc", "a\nx\nb\nc", "a\nb\nc\nx", true],
  ["a block moved past its section", "a\nb\nc", "a\nx\ny\nb\nc", "a\nb\nc\nx\ny", true],
  ["a deleted paragraph", "a\nb\nc\nd", "a\nd", "a\nc\nd", true],
  ["a deleted final line", "go\nstop", "go", "start\ngo\nstop", true],
  ["a blank paragraph", "a\nb", "a\n\nb", "a\nb", true],
  ["a removed blank line", "a\n\nb", "a\nb", "a\n\nb", true],
  ["the second heading lost its line", "# A\ngo\n# B", "# A\ngo\n# B\ngo", "# A\ngo\ngo\n# B", true],
  ["a checklist item restored", "- [ ] a\n- [x] b", "- [ ] a", "- [x] a\n- [x] b", true],
  ["the other checklist changed", "# A\n- [ ] a\n# B", "# A\n- [ ] a\n# B\n- [ ] a", "# A\n- [x] a\n# B\n- [ ] a", false],
  ["a block moved back", "a\nb\nc\nd\ne\nf", "e\nf\na\nb\nc\nd", "b\nc\ne\nf\na\nd", true],
  ["a moved line removed", "a\nb\nc\nd", "d\na\nb\nc", "a\nb\nc", true],
  ["a copy restored under its heading", "# A\ngo\n# B\ngo", "# A\n# B\ngo", "# A\ngo\n# B\ngo", true],
  ["a removed line back under another heading", "# A\ngo\n# B", "# A\n# B", "# A\n# B\ngo", true],
  ["a removed line back after the line that followed it", "a\nwait\nb", "a\nb", "b\nwait", true],
  ["a removed line back beside a line I moved", "a\nb\nc\nd", "a\nc\nb", "t\nc\nd\nb", true],
  ["a replaced line back above its neighbour", "a\nb\nc", "a\nb\nx", "a\nc\nb\nx", true],
  ["an empty line added elsewhere after one was removed", "a\n\nb\nc", "a\nb\nc", "a\nb\n\nc", false],
  ["a moved block kept", "a\nb\nc\nd\ne\nf", "e\nf\na\nb\nc\nd", "e\nf\na\nc\nb\nd", false],
  ["a moved pair reversed in place", "a\nb\nc\nd\ne", "d\ne\na\nb\nc", "e\nd\na\nb\nc", true],
  ["a moved pair split across sections", "a\nb\nc\nd\ne", "d\ne\na\nb\nc", "d\na\nb\ne\nc", true],
  ["an insertion moved beyond a missing neighbour", "a\nb\nc\nd", "a\nx\nb\nc\nd", "a\nc\nd\nx", true],
  ["both neighbours replaced", "a\nb\nc\nd", "a\nb\nx\nc\nd", "a\nB\nx\nC\nd", false],
  ["a deletion restored beside a move", "a\nb\nwait\nc\nd", "a\nb\nc\nd", "b\na\nwait\nc\nd", true],
  ["a deleted copy back instead of the other one", "# A\ngo\n# B\ngo", "# A\n# B\ngo", "# A\ngo\n# B", true],
  ["a checklist item lost between headings", "# A\n# B\n# C", "# A\n- [x] go\n# B\n# C", "# A\n# C\n- [x] go", true],
  ["one of two new blanks gone", "a\nb", "a\n\n\nb", "a\n\nb", true],
  ["an unrelated heading rename", "# A\ngo\n# B", "# A\ngo\n# B\ngo", "# Start\ngo\n# B\ngo", false],
  ["a deletion next to another deletion", "a\nb\nc\nd", "a\nb\nd", "a\nd", false],
  ["a deleted line still gone after the neighbours trade places", "a\nwait\nb", "a\nb", "b\na", false],
  ["two inserted steps reversed across a removed line", "a\nb\nc", "a\nx\nb\ny\nc", "a\ny\nx\nc", true],
  ["an unrelated deletion", "a\nb\nc\nd", "a\nc\nd", "a\nc", false],
])("checks the saved edit in place: %s", async (_, base, mine, theirs, lost) => {
  const { server, h } = await lostAnswer(base, mine);
  server.idle();
  server.agentPost("t_1", theirs);
  const out = await h.save(note(mine));
  expect(out.text.body).toBe(theirs);
  if (lost) expect(out.strip).toMatchObject({ version: 2 });
  else expect(out.strip).toBeUndefined();
});

it("shows the saved order across a rewrite larger than the line comparison limit", async () => {
  const steps = Array.from({ length: 2100 }, (_, i) => `step ${i}`);
  const base = [...steps, "lock"].join("\n");
  const mine = ["lock", ...steps].join("\n");
  const theirs = [steps[1000], "lock", ...steps.slice(0, 1000), ...steps.slice(1001)].join("\n");
  const { server, h } = await lostAnswer(base, mine);
  server.idle();
  server.agentPost("t_1", theirs);
  const out = await h.save(note(mine));
  expect(out.text.body).toBe(theirs);
  expect(out.strip).toMatchObject({ version: 2 });
});

it("shows the lost deletion even when the title saved with it stays", async () => {
  const { server, h } = await lostAnswer("wait\nship", "ship", "Plan");
  server.idle();
  server.agentPost("t_1", "wait\nship");
  const out = await h.save(note("ship", "Plan"));
  expect(out.text.title).toBe("Plan");
  expect(out.strip).toMatchObject({ version: 2 });
});

it("does not warn about a deletion I reversed locally", async () => {
  const { server, h } = await lostAnswer("wait\nship\nend", "ship\nend");
  server.idle();
  server.agentPost("t_1", "wait\nship\ndone");
  const out = await h.save(note("wait\nship\nend"));
  expect(out.text.body).toBe("wait\nship\ndone");
  expect(out.strip).toBeUndefined();
});

it("checks the second copy even after I changed the first locally", async () => {
  const { server, h } = await lostAnswer("a\ngo\nb", "a\ngo\nb\ngo");
  server.idle();
  server.agentPost("t_1", "a\ngo\nb");
  const out = await h.save(note("a\nstop\nb\ngo"));
  expect(out.text.body).toBe("a\nstop\nb");
  expect(out.strip).toMatchObject({ version: 2 });
});

it("does not warn when only an unrelated line changes and my two copies stay", async () => {
  const mine = "go\ngo\nstop";
  const { server, h } = await lostAnswer("go\nstop", mine);
  server.idle();
  server.agentPost("t_1", "go\ngo\nwait");
  const out = await h.save(note(mine));
  expect(out.strip).toBeUndefined();
  expect(out.text.body).toBe("go\ngo\nwait");
});

it("does not warn about a line I took out myself after the unanswered save", async () => {
  const { server, h } = await lostAnswer("go", "go\nwait");
  server.idle();
  server.agentPost("t_1", "go");
  expect((await h.save(note("go"))).strip).toBeUndefined();
});

it("shows the version with my title even when the same words remain in the body", async () => {
  const { server, h } = await lostAnswer("do not ship", "do not ship", "do not ship");
  server.idle();
  server.notes.get("t_1")!.versions.push({ title: "Later", body: "do not ship", files: [], by: { kind: "owner" } });
  server.drafts.clear();
  const out = await h.save(note("do not ship", "do not ship"));
  expect(out.strip).toMatchObject({ version: 2, action: "Show version 2" });
  expect(out.text.title).toBe("Later");
});

it("a new title since a save without an answer stays", async () => {
  const { server, h } = await lostAnswer("one", "one", "Mine");
  server.idle();
  server.notes.get("t_1")!.versions.push({ title: "Later", body: "one", files: [], by: { kind: "owner" } });
  server.drafts.clear();
  const out = await h.save(note("one", "Mine"));
  expect(out.text.title).toBe("Later");
  expect(out.strip).toMatchObject({ version: 2 });
});

it("a file taken out since a save without an answer stays out", async () => {
  const { server, hold } = world();
  server.note("t_1", "one");
  const h = hold({ artifactId: "t_1" });
  await h.open();
  const mine = { ...note("one more"), files: [{ name: "a.png", sha256: "a", size: 1, type: "image/png" }] };
  server.state.loseAnswer = true;
  await expect(h.save(mine)).rejects.toThrow();
  server.idle();
  server.agentPost("t_1", "one more");
  server.drafts.values().next().value!.files = [];
  expect((await h.save(mine)).text.files).toEqual([]);
});

it("says which version has a line of a save without an answer that an agent took out", async () => {
  const { server, h } = await lostAnswer("one\ntwo\nthree", "one\nTWO\nthree");
  server.idle();
  server.agentPost("t_1", "one\nthree");
  const out = await h.save(note("one\nTWO\nthree"));
  expect(out.strip).toMatchObject({ version: 2, action: "Show version 2" });
  expect(out.text.body).toBe("one\nthree");
});

it("says that words of a save without an answer were replaced, and which version has them", async () => {
  const { server, hold } = world();
  server.note("t_1", "alpha");
  const a = hold({ artifactId: "t_1" });
  await a.open();
  const b = hold({ artifactId: "t_1" });
  await b.open();
  server.state.loseAnswer = true;
  await expect(a.save(note("alpha from a"))).rejects.toThrow();
  await b.save(note("alpha from b"));
  const out = await a.save(note("alpha from a"));
  expect(out.strip).toMatchObject({ version: 2, action: "Show version 2" });
  expect(out.text.body).toBe("alpha from b");
  expect(server.versions("t_1")[1]).toBe("alpha from a");
});

it("a line of a live draft that a save without an answer began is there once, before any version has it", async () => {
  const { server, hold, h } = await lostAnswer("one\ntwo", "one\nunique\ntwo");
  const other = hold({ artifactId: "t_1" });
  await other.open();
  await other.save(note("one\nunique\ntwo changed"));
  expect(server.versions("t_1")).toEqual(["one\ntwo"]);
  expect((await h.save(note("one\nunique\ntwo"))).text.body).toBe("one\nunique\ntwo changed");
});

it("a line stays twice in a live draft when another of two saves without an answer may have begun it", async () => {
  const { server, hold, h } = await lostAnswer("one\ntwo", "one\nunique\ntwo");
  server.state.down = true;
  await expect(h.save(note("one\nunique\ntwo\nmore"))).rejects.toThrow();
  server.state.down = false;
  const other = hold({ artifactId: "t_1" });
  await other.open();
  await other.save(note("one\nunique\ntwo changed"));
  const { text } = await h.save(note("one\nunique\ntwo\nmore"));
  expect(text.body.split("\n")).toEqual(expect.arrayContaining(["unique", "two changed", "more"]));
});

it("a new note keeps every line of both after a first save without an answer, none twice", async () => {
  const { server, hold } = world();
  const h = hold();
  server.state.loseAnswer = true;
  await expect(h.save(note("one\nunique\ntwo"))).rejects.toThrow();
  const other = hold({ draftId: [...server.drafts.keys()][0] });
  await other.open();
  await other.save(note("one\nunique\ntwo changed"));
  expect((await h.save(note("one\nunique\ntwo"))).text.body).toBe("one\nunique\ntwo\ntwo changed");
});

it("a new note that is known by its canvas goes on from the first save, once a version has it", async () => {
  const { server, hold } = world();
  const h = hold();
  server.state.loseAnswer = true;
  await expect(h.save(note("one\nTWO"))).rejects.toThrow();
  server.idle();
  const [ref] = server.drafts.keys();
  expect(h.isAbout({ ref, thread: "t_1" })).toBe(true);
  server.agentPost("t_1", "one\nTWO agent");
  expect((await h.save(note("one\nTWO"))).text.body).toBe("one\nTWO agent");
});

for (const how of ["the same editor", "one that goes on from what was stored"])
  it(`the middle one of three saves without an answer arrived: ${how} knows it as its own`, async () => {
    const { server } = world();
    let away = true;
    const client = createClient({ fetch: (...args) => (away ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
    let h = new NoteHold(client);
    await expect(h.save(note("pa"))).rejects.toThrow();
    away = false;
    server.state.loseAnswer = true;
    await expect(h.save(note("pack"))).rejects.toThrow();
    away = true;
    await expect(h.save(note("pack bags"))).rejects.toThrow();
    away = false;
    if (how !== "the same editor") h = NoteHold.from(client, JSON.parse(JSON.stringify(h.snapshot(note("pack bags")))));
    const { text } = await h.save(note("pack bags\nlast"));
    expect(text.body).toBe("pack bags\nlast");
    expect([...server.drafts.values()].map((d) => d.body)).toEqual(["pack bags\nlast"]);
  });

it("a text that was next to go when the state was stored is known later, also after an earlier one got no answer", async () => {
  const { server } = world();
  let away = true;
  const client = createClient({ fetch: (...args) => (away ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const h = new NoteHold(client);
  await expect(h.save(note("pa"))).rejects.toThrow();
  away = false;
  const stored = h.snapshot(note("pack"));
  await h.save(note("pack"));
  const { text } = await NoteHold.from(client, stored).save(note("pack bags"));
  expect(text.body).toBe("pack bags");
  // Somebody else's text is still kept beside mine.
  const [draft] = server.drafts.values();
  Object.assign(draft!, { body: "theirs", revision: draft!.revision + 1 });
  expect((await NoteHold.from(client, stored).save(note("mine"))).text.body).toBe("mine\ntheirs");
});

/** Three saves without an answer, of which only the middle one arrived: "unique" went in between two lines. */
async function middleArrived(title = "T") {
  const { server } = world();
  server.note("t_1", "one\ntwo\nthree");
  let away = true;
  const client = createClient({ fetch: (...args) => (away ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const h = new NoteHold(client, { artifactId: "t_1" });
  away = false;
  await h.open();
  away = true;
  await expect(h.save(note("one\nuni\ntwo\nthree", title))).rejects.toThrow();
  away = false;
  server.state.loseAnswer = true;
  await expect(h.save(note("one\nunique\ntwo\nthree", title))).rejects.toThrow();
  away = true;
  await expect(h.save(note("one\nunique\ntwo\nthree\nmore", title))).rejects.toThrow();
  away = false;
  return { server, client, h };
}

for (const how of ["the same editor", "one that goes on from what was stored"])
  for (const title of ["T", "Trip"])
    it(`a line of the middle save is there once after edits here and by an agent around it: ${how}, titled ${title}`, async () => {
      const { server, client, h } = await middleArrived(title);
      server.idle();
      server.agentPost("t_1", "one agent\nunique\ntwo\nthree");
      const mine = note("one\nunique\ntwo mine\nthree\nmore", title);
      const at = how === "the same editor" ? h : NoteHold.from(client, JSON.parse(JSON.stringify(h.snapshot(mine))));
      const { text } = await at.save(mine);
      expect(text).toMatchObject({ title, body: "one agent\nunique\ntwo mine\nthree\nmore" });
      expect(server.text("t_1")).toBe(text.body);
    });

it("a line of the middle save stays twice when the version with it is an agent's", async () => {
  const { server, h } = await middleArrived();
  server.drafts.clear();
  server.agentPost("t_1", "one\nunique\ntwo\nthree");
  server.agentPost("t_1", "one\nunique\ntwo agent\nthree");
  const { text } = await h.save(note("one\nunique\ntwo\nthree\nmore"));
  expect(text.body.split("\n").filter((line) => line === "unique")).toHaveLength(2);
  expect(text.body).toContain("two agent");
});

it("a word of somebody else beside a line of the middle save stays", async () => {
  const { server, h } = await middleArrived();
  server.idle();
  server.agentPost("t_1", "one\nunique agent\ntwo\nthree");
  const out = await h.save(note("one\nunique mine\ntwo\nthree\nmore"));
  expect(out.text.body).toBe("one\nunique mine\ntwo\nthree\nmore");
  expect(out.strip).toMatchObject({ version: 3 });
});

it("keeps an agent's independent line even when it matches an offline attempt exactly", async () => {
  const { server } = world();
  server.note("t_1", "one\ntwo");
  let away = false;
  const client = createClient({ fetch: (...args) => (away ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const h = new NoteHold(client, { artifactId: "t_1" });
  await h.open();
  away = true;
  for (const body of ["one\nwa\ntwo", "one\nwait\ntwo", "one\ntwo\nmore"]) await expect(h.save(note(body))).rejects.toThrow();
  away = false;
  server.agentPost("t_1", "one\nwait\ntwo");
  expect((await h.save(note("one\ntwo\nmore"))).text.body).toBe("one\nwait\ntwo\nmore");
});

for (const how of ["same editor", "restored", "snapshot", "sending", "restart midway"] as const)
  for (const title of ["T", "Trip"])
    it(`keeps a middle save through a long outage: ${how}, titled ${title}`, async () => {
      const { server, client, h } = await middleArrived(title);
      server.state.down = true;
      let at = h;
      let more = "more";
      for (let i = 0; i < 21; i++) {
        more += ` ${i}`;
        const next = note(`one\nunique\ntwo\nthree\n${more}`, title);
        const state = how === "sending" ? at.sending(next) : at.snapshot(next);
        expect(state.tried?.length).toBeLessThanOrEqual(20);
        if ((how === "restart midway" && i === 10) || ((how === "snapshot" || how === "sending") && i === 19))
          at = NoteHold.from(client, JSON.parse(JSON.stringify(state)));
        await expect(at.save(next)).rejects.toThrow();
      }
      server.idle();
      server.agentPost("t_1", "one agent\nunique\ntwo\nthree");
      const mine = note(`one\nunique\ntwo mine\nthree\n${more}\nrepeat\nrepeat`, title);
      if (how === "restored") at = NoteHold.from(client, JSON.parse(JSON.stringify(at.snapshot(mine))));
      server.state.down = false;
      const before = server.calls.length;
      const { text } = await at.save(mine);
      expect(text).toEqual({ ...mine, body: mine.body.replace("one", "one agent") });
      expect(server.text("t_1")).toBe(text.body);
      expect(server.calls[before]?.method).toBe("GET");
    });

it("checks the earlier draft before another distinct choice at the limit", async () => {
  const { server, hold } = world();
  server.note("t_1", "shown");
  server.oldDraft("d_old", "t_1", "shown\nprivate");
  const h = hold({ artifactId: "t_1" });
  await h.open();
  server.state.down = true;
  for (let i = 0; i < 23; i++) await expect(h.useOld(note(`${i}\nshown`))).rejects.toThrow();
  server.state.down = false;
  const before = server.calls.length;
  expect((await h.useOld(note("latest\nshown"))).body).toBe("latest\nshown\nprivate");
  expect(server.calls[before]?.method).toBe("GET");
});

it("a line is there once after a typo was undone while offline and a later save lost its answer", async () => {
  const { server } = world();
  server.note("t_1", "one\ntwo");
  let away = false;
  const client = createClient({ fetch: (...args) => (away ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const h = new NoteHold(client, { artifactId: "t_1" });
  await h.open();
  await h.save(note("one\ntwo\nthree"));
  away = true;
  for (const body of ["one\ntwo\nthree typo", "one\ntwo\nthree"]) await expect(h.save(note(body))).rejects.toThrow();
  away = false;
  server.idle();
  server.state.loseAnswer = true;
  await expect(h.save(note("one\nnew\ntwo\nthree"))).rejects.toThrow();
  const { text } = await h.save(note("one\nnew\ntwo mine\nthree"));
  expect(text.body).toBe("one\nnew\ntwo mine\nthree");
  expect(server.text("t_1")).toBe(text.body);
});

it("knows the first of many unanswered saves when it arrives only after the read at the limit", async () => {
  const { server } = world();
  server.note("t_1", "one\ntwo");
  const onTheWay: (() => Promise<unknown>)[] = [];
  let slow = false;
  const client = createClient({
    fetch: (input, init) => {
      if (!slow || (init?.method ?? "GET") === "GET") return server.fetch(input, init);
      onTheWay.push(() => server.fetch(input, init));
      return Promise.reject(new TypeError("network"));
    },
  });
  const h = new NoteHold(client, { artifactId: "t_1" });
  await h.open();
  await h.save(note("one\ntwo\nthree"));
  slow = true;
  let line = "w";
  for (let i = 0; i < 23; i++) {
    line += ` ${i}`;
    await expect(h.save(note(`one\n${line}\ntwo\nthree`))).rejects.toThrow();
  }
  await onTheWay[0]?.();
  slow = false;
  const mine = note(`one\n${line} end\ntwo\nthree`);
  expect((await h.save(mine)).text.body).toBe(mine.body);
  expect(server.text("t_1")).toBe(mine.body);
});
