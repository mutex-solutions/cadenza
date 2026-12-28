import { expect, it, vi } from "vitest";
import { fullLine, PeopleList, peoplePlaceholder } from "./peopleList.ts";

/** Knows nothing of emails: a person is anything without "!". */
const list = () => new PeopleList((typed) => (typed.includes("!") ? { name: typed, wrong: "No !" } : { name: typed }));
const names = (p: PeopleList) => p.getState().boxes.map((b) => b.name);
/** Text arrives a letter at a time. */
const write = (p: PeopleList, text: string) => [...text].forEach((c) => p.type(p.getState().typed + c));

it("makes a box of what is typed at a comma, a semicolon and Enter, and tells who listens", () => {
  const p = list();
  const heard = vi.fn();
  const stop = p.subscribe(heard);
  expect(peoplePlaceholder(p.getState())).toBe("@name or email");
  write(p, "mai,bao; chi");
  expect([names(p), p.getState().typed]).toEqual([["mai", "bao"], "chi"]);
  p.add();
  expect([names(p), p.getState().typed]).toEqual([["mai", "bao", "chi"], ""]);
  expect(p.getState().said).toBe("chi added. 3 people.");
  expect(peoplePlaceholder(p.getState())).toBe("Add more");
  heard.mockClear();
  stop();
  p.add();
  expect(heard).not.toHaveBeenCalled();
});

it("makes a box of each in a pasted list, after what was typed, and leaves one pasted address in the field", () => {
  const p = list();
  p.type("mai");
  expect(p.paste("a@x.com\nb@x.com")).toBe(true);
  expect(names(p)).toEqual(["mai", "a@x.com", "b@x.com"]);
  expect(p.paste("c@x.com")).toBe(false);
  expect(names(p)).toHaveLength(3);
});

it("takes a list that arrives in the field at once, as on a phone, also its last person", () => {
  const p = list();
  p.type("a@x.com b@x.com, c@x.com");
  expect([names(p), p.getState().typed]).toEqual([["a@x.com", "b@x.com", "c@x.com"], ""]);
  p.type("d@x.com, e");
  expect(names(p)).toHaveLength(5);
});

it("leaves words with spaces in the field while they are typed", () => {
  const p = list();
  write(p, "Mai Tran");
  expect([names(p), p.getState().typed]).toEqual([[], "Mai Tran"]);
});

it("adds a person once, however they are written, and says so", () => {
  const p = list();
  p.type("@Bao, MAI@x.com, ");
  p.type("bao,");
  expect(names(p)).toEqual(["@Bao", "MAI@x.com"]);
  expect(p.getState().said).toBe("bao is already in the list. 2 people.");
  p.paste("mai@x.com, chi, chi");
  expect(names(p)).toEqual(["@Bao", "MAI@x.com", "chi"]);
});

it("keeps a wrong one marked, out of those to use, until it is corrected", () => {
  const p = list();
  p.paste("mai, b!o");
  expect(p.getState().boxes[1]).toMatchObject({ name: "b!o", wrong: "No !" });
  expect(p.getState().said).toBe("mai added. b!o: No ! 2 people.");
  expect(p.ready().map((b) => b.name)).toEqual(["mai"]);
  p.type("chi");
  p.change(p.getState().boxes[1]!.id);
  expect([names(p), p.getState().typed]).toEqual([["mai", "chi"], "b!o"]);
});

it("removes by its button, and the last one only from the empty field", () => {
  const p = list();
  p.paste("mai, bao, chi");
  p.remove(p.getState().boxes[0]!.id);
  expect([names(p), p.getState().said]).toEqual([["bao", "chi"], "mai removed. 2 people."]);
  p.type("x");
  p.removeLast();
  expect(names(p)).toEqual(["bao", "chi"]);
  p.type("");
  p.removeLast();
  p.removeLast();
  p.removeLast();
  expect([names(p), p.getState().said]).toEqual([[], "bao removed. 0 people."]);
});

it("counts what is typed too, but nobody twice and nobody wrong", () => {
  const p = list();
  expect(p.count()).toBe(0);
  p.paste("mai, b!o");
  p.type("MAI");
  expect(p.count()).toBe(1);
  p.type("bao");
  expect(p.count()).toBe(2);
  p.type("ba!");
  expect(p.count()).toBe(1);
});

it("holds 60; the rest stays typed, and becomes boxes when there is room", () => {
  const p = list();
  p.paste(Array.from({ length: 62 }, (_, i) => `p${i}@x.com`).join("\n"));
  expect(names(p)).toHaveLength(60);
  expect(p.getState().typed).toBe("p60@x.com, p61@x.com");
  expect(p.count()).toBe(60);
  expect(p.getState().said).toBe("60 added. 60 people.");
  expect(fullLine(p.getState())).toMatch(/^At most 60 people/);
  for (const b of p.ready()) p.done(b.id);
  expect(fullLine(p.getState())).toBe("");
  p.add();
  expect(names(p)).toEqual(["p60@x.com", "p61@x.com"]);
});

it("changes nothing by hand while busy; a failed one keeps its id unless the next try is a new one", () => {
  const p = list();
  p.paste("mai, bao, chi");
  const [mai, bao, chi] = p.getState().boxes.map((b) => b.id) as [string, string, string];
  p.busy(true);
  p.remove(mai);
  p.change(mai);
  expect(names(p)).toHaveLength(3);
  p.done(mai);
  p.failed(bao, "No answer");
  p.failed(chi, "Nobody", true);
  p.busy(false);
  expect(p.getState().said).toBe("chi: Nobody");
  expect(p.getState().boxes).toEqual([
    { id: bao, name: "bao", failed: "No answer" },
    { id: expect.not.stringMatching(chi), name: "chi", failed: "Nobody" },
  ]);
  expect(p.ready()).toHaveLength(2);
  p.busy(true);
  expect(p.getState().boxes.some((b) => b.failed)).toBe(false);
});

it("keeps what was typed beside a person copied from a mail program, on the web and as a phone gives it", () => {
  const web = list();
  web.type("bao");
  web.paste("Mai Tran <mai@x.com>");
  const phone = list();
  phone.type("bao");
  phone.type("baoMai Tran <mai@x.com>");
  expect([names(web), names(phone)]).toEqual([
    ["bao", "mai@x.com"],
    ["bao", "mai@x.com"],
  ]);
});

it("doesn't join a typed name to the first of a list that arrives after it", () => {
  const p = list();
  p.type("mai");
  p.type("maibao@x.com, chi@x.com");
  expect(names(p)).toEqual(["mai", "bao@x.com", "chi@x.com"]);
});

it("takes a list that replaces the text on a phone, also when it starts with the same letters", () => {
  const p = list();
  p.type("mai");
  p.type("mai@x.com, bao@x.com");
  expect(names(p)).toEqual(["mai@x.com", "bao@x.com"]);
  p.type("@chi");
  p.type("@dan, @lan");
  expect(names(p).slice(2)).toEqual(["@dan", "@lan"]);
});

it("replaces exactly what was selected when a phone's paste arrives as the new text", () => {
  const paste = (typed: string, text: string, ...selected: [number, number][]) => {
    const p = list();
    p.type(typed);
    p.type(
      text,
      selected.map(([start, end]) => ({ start, end })),
    );
    return [...names(p), p.getState().typed];
  };
  // All of it, by a list that starts with the same letters; also when the cursor after the paste is told first.
  expect(paste("@alex", "@alexander, @bao", [0, 5])).toEqual(["@alexander", "@bao", ""]);
  expect(paste("@alex", "@alexander, @bao", [16, 16], [0, 5])).toEqual(["@alexander", "@bao", ""]);
  // Behind it, with and without a space of its own.
  expect(paste("@alex", "@alex@ander, @bao", [5, 5])).toEqual(["@alex", "@ander", "@bao", ""]);
  expect(paste("mai", "maimai@x.com, bao@x.com", [23, 23], [3, 3])).toEqual(["mai", "mai@x.com", "bao@x.com", ""]);
  // A part of it, and a list shorter than what it replaces.
  expect(paste("chi xyz", "chi dan, lan", [4, 7])).toEqual(["chi", "dan", "lan", ""]);
  expect(paste("somebody long", "a@x, b@x", [0, 13])).toEqual(["a@x", "b@x", ""]);
  // A letter or one name is typed text; a selection that doesn't fit the new text is an old one.
  expect(paste("ma", "mai", [2, 2])).toEqual(["mai"]);
  expect(paste("ma", "bao", [0, 2])).toEqual(["bao"]);
  expect(paste("mai", "maibao@x.com, chi@x.com", [0, 9])).toEqual(["mai", "bao@x.com", "chi@x.com", ""]);
});

it("keeps one that may have worked out of those to use, with its reason, until it is put back or added again", () => {
  const p = list();
  p.paste("mai, bao");
  const [mai] = p.getState().boxes;
  p.hold(mai!.id, "Look first");
  p.busy(true);
  p.busy(false);
  expect(p.getState().boxes[0]).toMatchObject({ name: "mai", failed: "Look first" });
  expect([p.ready().map((b) => b.name), p.next(), p.count()]).toEqual([["bao"], ["bao"], 1]);
  p.change(mai!.id);
  p.add();
  expect(p.next()).toEqual(["bao", "mai"]);
});

it("is never empty while its only box goes back into the field", () => {
  const p = list();
  p.paste("Mai <b!d@x.com>");
  const empty = vi.fn();
  p.subscribe(() => p.getState().boxes.length || p.getState().typed || empty());
  p.change(p.getState().boxes[0]!.id);
  expect(p.getState().typed).toBe("b!d@x.com");
  expect(empty).not.toHaveBeenCalled();
});

it("drops the selected text a paste replaces, and an @ typed before it", () => {
  const p = list();
  p.type("@alex");
  p.paste("@mai, @bao", 0, 5);
  expect([names(p), p.getState().typed]).toEqual([["@mai", "@bao"], ""]);
  p.type("chi x");
  p.paste("dan, lan", 3, 5);
  expect(names(p).slice(2)).toEqual(["chi", "dan", "lan"]);
  p.type("@");
  p.paste("@kim, @ngoc");
  expect(names(p).slice(5)).toEqual(["@kim", "@ngoc"]);
});

it("doesn't put a box back to be corrected while the rest of a long list fills the field, and says so", () => {
  const p = list();
  p.paste(["b!d", ...Array.from({ length: 61 }, (_, i) => `p${i}`)].join(", "));
  const before = p.getState();
  expect(before.typed).toBe("p59, p60");
  expect(fullLine(before)).toMatch(/Send or remove some before you change a marked one\.$/);
  p.change(before.boxes[0]!.id);
  expect([p.getState().boxes, p.getState().typed]).toEqual([before.boxes, before.typed]);
  expect(p.getState().said).toBe("Send or remove some before you change a marked one.");
  // With room for all that is typed it goes, and nobody is lost.
  p.remove(before.boxes[5]!.id);
  expect(fullLine(p.getState())).toBe("");
  p.change(before.boxes[0]!.id);
  expect([names(p).length, names(p).at(-1), p.getState().typed]).toEqual([60, "p60", "b!d"]);
});

it("names who a press takes: what fits, without the wrong ones", () => {
  const p = list();
  p.paste(["b!d", ...Array.from({ length: 61 }, (_, i) => `p${i}`)].join(", "));
  expect(p.count()).toBe(59);
  expect(p.next()).toHaveLength(59);
  for (const b of p.ready()) p.done(b.id);
  expect(p.next()).toEqual(["p59", "p60"]);
});

it("puts somebody who was offered in place of what was typed to find them", () => {
  const p = new PeopleList((name) => ({ name }));
  p.type("@bao,");
  p.type("@mai");
  p.choose("@mai.tran");
  expect(p.getState()).toMatchObject({ typed: "", boxes: [{ name: "@bao" }, { name: "@mai.tran" }] });
});

it("adds somebody chosen beside the field once, and keeps what is typed", () => {
  const p = list();
  p.type("ch");
  p.put("@mai");
  p.put("@mai");
  expect([names(p), p.getState().typed]).toEqual([["@mai"], "ch"]);
});

it("marks a typed @name too when asked, and leaves other words typed", () => {
  const p = list();
  p.type("@mai");
  p.doubtHandles("Somebody else?", true);
  expect(p.getState()).toMatchObject({ typed: "", boxes: [{ name: "@mai", wrong: "Somebody else?" }] });
  expect(p.ready()).toEqual([]);
  for (const typed of ["bao@x.com", "mai@", ""]) {
    const other = list();
    other.type(typed);
    other.doubtHandles("Somebody else?", true);
    expect(other.getState()).toMatchObject({ typed, boxes: [] });
  }
});

it("marks every @name to be looked at again, and takes it back once it was", () => {
  const p = list();
  p.type("@mai, bao@x.com, ");
  p.doubtHandles("Somebody else?");
  expect(p.getState().boxes.map((b) => b.wrong)).toEqual(["Somebody else?", undefined]);
  expect(p.ready().map((b) => b.name)).toEqual(["bao@x.com"]);
  p.change(p.getState().boxes[0]!.id);
  p.add();
  expect(p.ready().map((b) => b.name)).toEqual(["bao@x.com", "@mai"]);
});
