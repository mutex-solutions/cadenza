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
  expect(peoplePlaceholder(p.getState())).toBe("Add @handles or emails");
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
