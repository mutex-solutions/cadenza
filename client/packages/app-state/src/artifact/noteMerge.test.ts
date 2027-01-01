import { describe, expect, it } from "vitest";
import { sameText, type DraftText } from "./draftTexts.ts";
import { mergeLines, mergeNote } from "./noteMerge.ts";

const file = (name: string, sha256 = name) => ({ name, sha256, size: 1, type: "image/png" });
const note = (title: string, body: string, files = [] as ReturnType<typeof file>[]): DraftText => ({ title, body, files });

describe("mergeLines", () => {
  it("keeps a line both texts have when its new place falls inside a clash", () => {
    expect(mergeLines("a\nb\nword", "edited\nb\nword", "x\nword\nb")).toEqual({ text: "edited\nword\nb", clashes: 1 });
    // A second occurrence at the clash isn't needed if another survived.
    expect(mergeLines("a\nb\nword", "edited\nb\nword", "x\nword\nb\nword").text).toBe("edited\nb\nword");
  });

  it("takes their text when I wrote nothing, and mine when they wrote nothing", () => {
    expect(mergeLines("a\nb", "a\nb", "a\nB")).toEqual({ text: "a\nB", clashes: 0 });
    expect(mergeLines("a\nb", "A\nb", "a\nb")).toEqual({ text: "A\nb", clashes: 0 });
    expect(mergeLines("a", "same", "same")).toEqual({ text: "same", clashes: 0 });
  });

  it("brings in lines only they changed, added or removed, around mine", () => {
    const base = "one\ntwo\nthree\nfour\nfive\n";
    const mine = "one\ntwo and me\nthree\nfour\nfive\n";
    const theirs = "zero\none\ntwo\nthree\nfive\nsix\n";
    expect(mergeLines(base, mine, theirs)).toEqual({ text: "zero\none\ntwo and me\nthree\nfive\nsix\n", clashes: 0 });
  });

  it("keeps my line where both changed the same line, and counts the place", () => {
    const out = mergeLines("a\nb\nc\nd", "a\nmine\nc\nd", "a\ntheirs\nc\nD");
    expect(out).toEqual({ text: "a\nmine\nc\nD", clashes: 1 });
  });

  it("keeps their lines under mine where both changed the same line, when asked to keep theirs", () => {
    const out = mergeLines("a\nb\nc\nd", "a\nmine\nc\nd", "a\ntheirs\nc\nD", true);
    expect(out).toEqual({ text: "a\nmine\ntheirs\nc\nD", clashes: 1 });
    // The other side, merging what came of it, adds no line twice.
    const back = mergeLines("a\ntheirs\nc\nD", "a\ntheirs again\nc\nD", out.text, true);
    expect(back.text).toBe("a\nmine\ntheirs again\nc\nD");
  });

  it("counts no clash when both made the same change", () => {
    expect(mergeLines("a\nb\nc", "a\nB\nc\nmine", "a\nB\nc")).toEqual({ text: "a\nB\nc\nmine", clashes: 0 });
    expect(mergeLines("a\nb\nc\nd", "a\nB\nc\nd", "a\nB\nc\nD")).toEqual({ text: "a\nB\nc\nD", clashes: 0 });
  });

  it("keeps my lines removed when they changed them, and my change when they removed the line", () => {
    expect(mergeLines("a\nb\nc", "a\nc", "a\nB\nc")).toEqual({ text: "a\nc", clashes: 1 });
    expect(mergeLines("a\nb\nc", "a\nB\nc", "a\nc")).toEqual({ text: "a\nB\nc", clashes: 1 });
  });

  it("takes both where each changed another line, also lines next to each other", () => {
    expect(mergeLines("a\nb\nc\nd", "a\nB\nc\nd", "a\nb\nC\nd")).toEqual({ text: "a\nB\nC\nd", clashes: 0 });
  });

  it("brings in a line they added right after the line I am writing, and before it", () => {
    expect(mergeLines("a\nb", "a\nb and more", "a\nb\nagent")).toEqual({ text: "a\nb and more\nagent", clashes: 0 });
    expect(mergeLines("a\nb", "a\nb and more", "a\nagent\nb")).toEqual({ text: "a\nagent\nb and more", clashes: 0 });
  });

  it("keeps mine where they added a line inside lines I rewrote", () => {
    expect(mergeLines("a\nb\nc\nd", "a\nmine\nd", "a\nb\nagent\nc\nd")).toEqual({ text: "a\nmine\nd", clashes: 1 });
  });

  it("keeps both where each added lines in another place", () => {
    expect(mergeLines("a\nb\nc", "mine\na\nb\nc", "a\nb\nc\ntheirs")).toEqual({ text: "mine\na\nb\nc\ntheirs", clashes: 0 });
  });

  it("keeps both, mine first, where both added lines at the same place", () => {
    expect(mergeLines("a\n", "a\nmine\n", "a\ntheirs\n")).toEqual({ text: "a\nmine\ntheirs\n", clashes: 0 });
    expect(mergeLines("a\n", "a\nsame\n", "a\nsame\n")).toEqual({ text: "a\nsame\n", clashes: 0 });
  });

  it("changes no byte of a line: carriage returns, tabs, spaces at the end and a missing last newline stay", () => {
    const base = "a \r\n\tb\r\nc";
    expect(mergeLines(base, "a \r\n\tb\r\nc\r\nmine  ", "top\r\na \r\n\tb\r\nc").text).toBe("top\r\na \r\n\tb\r\nc\r\nmine  ");
    expect(mergeLines("a\nb\n", "a\nb", "A\nb\n").text).toBe("A\nb");
  });

  it("merges two edits of a long note far apart", () => {
    const lines = Array.from({ length: 3000 }, (_, i) => `line ${i}`);
    const mine = [...lines];
    mine[10] = "mine";
    const theirs = [...lines];
    theirs[2900] = "theirs";
    theirs.splice(1500, 1);
    const want = [...mine];
    want[2900] = "theirs";
    want.splice(1500, 1);
    expect(mergeLines(lines.join("\n"), mine.join("\n"), theirs.join("\n"))).toEqual({ text: want.join("\n"), clashes: 0 });
  });

  it("ends on texts too different to compare line by line: mine stay", () => {
    const text = (word: string) => Array.from({ length: 2500 }, (_, i) => `${word} ${i}`).join("\n");
    const out = mergeLines(`start\n${text("base")}\nend`, `start\n${text("mine")}\nend`, `START\n${text("theirs")}\nend`);
    expect(out).toEqual({ text: `start\n${text("mine")}\nend`, clashes: 1 });
  });

  it("gives a text made of lines of mine and theirs only, with every line of mine that I changed", () => {
    let seed = 7;
    const next = (n: number) => (seed = (seed * 1103515245 + 12345) & 0x7fffffff) % n;
    const change = (lines: string[], who: string) => {
      const out = [...lines];
      for (let k = next(4); k > 0; k--) {
        const at = next(out.length + 1);
        const what = next(3);
        if (what === 0) out.splice(at, 0, `${who}${next(1000)}`);
        else if (what === 1) out.splice(at, 1);
        else if (at < out.length) out[at] = `${who}${next(1000)}`;
      }
      return out;
    };
    for (let run = 0; run < 500; run++) {
      const base = Array.from({ length: next(12) }, (_, i) => `b${i}`);
      const mine = change(base, "m");
      const theirs = change(base, "t");
      const out = mergeLines(base.join("\n"), mine.join("\n"), theirs.join("\n")).text.split("\n");
      for (const line of out) expect(line === "" || mine.includes(line) || theirs.includes(line)).toBe(true);
      // What I wrote is all there, in my order.
      const written = mine.filter((l) => l.startsWith("m"));
      expect(out.filter((l) => l.startsWith("m"))).toEqual(written);
      // Without me, their text comes whole; without them, mine.
      expect(mergeLines(base.join("\n"), base.join("\n"), theirs.join("\n")).text).toBe(theirs.join("\n"));
      expect(mergeLines(base.join("\n"), mine.join("\n"), base.join("\n")).text).toBe(mine.join("\n"));
    }
  });
});

describe("mergeNote", () => {
  it("merges the text by line and takes their title when I left it", () => {
    const out = mergeNote(note("Plan", "a\nb"), note("Plan", "a\nb\nmine"), note("Plan B", "A\nb"));
    expect(out).toEqual({ text: note("Plan B", "A\nb\nmine"), clashes: 0 });
  });

  it("keeps my title when both renamed, and counts it", () => {
    const out = mergeNote(note("Plan", "a"), note("Mine", "a"), note("Theirs", "a"));
    expect(out).toEqual({ text: note("Mine", "a"), clashes: 1 });
    expect(mergeNote(note("Plan", "a"), note("Same", "a"), note("Same", "a")).clashes).toBe(0);
    expect(mergeNote(note("Plan", "a"), note("Mine", "a"), note("Theirs", "a"), true).text).toEqual(note("Mine", "Theirs\na"));
  });

  it("gives independent pictures free names before merging identical lines and leaves existing edits alone", () => {
    const common = "![a](a%20b.png)";
    const base = note("t", "start", [file("old", "before")]);
    const mine = note("t", `start\n${common}\n[a b.png](<a b.png> "title")`, [
      file("a b.png", "local"),
      file("a b-2.png"),
      file("old", "edit"),
    ]);
    const theirs = note("t", `start\n${common}`, [file("a b.png", "remote"), file("a b-3.png"), file("old", "other")]);
    const out = mergeNote(base, mine, theirs).text;
    expect(out.body).toBe(`start\n![a](a%20b-4.png)\n[a b.png](<a%20b-4.png> "title")\n${common}`);
    expect(out.files).toEqual([file("a b-4.png", "local"), file("a b-2.png"), file("old", "edit"), ...theirs.files.slice(0, 2)]);
    expect(mergeNote(base, mine, mine).text).toEqual(mine);
  });

  it("keeps a new picture beside a line changed on both devices, without restoring the other words", () => {
    const mine = note("t", "mine\nend\n![mine](a.png)", [file("a.png", "local")]);
    const theirs = note("t", "![remote](a.png)\ntheirs\nend", [file("a.png", "remote")]);
    const out = mergeNote(note("t", "start\nend"), mine, theirs);
    expect(out.clashes).toBe(1);
    expect(out.text.body).toBe("mine\n![remote](a.png)\nend\n![mine](a-2.png)");
  });

  it("keeps files either side added and drops files either side removed", () => {
    const base = note("t", "", [file("a.png"), file("b.png"), file("c.png")]);
    const mine = note("t", "", [file("a.png"), file("c.png"), file("mine.png")]);
    const theirs = note("t", "", [file("a.png"), file("b.png"), file("theirs.png")]);
    expect(mergeNote(base, mine, theirs).text.files.map((f) => f.name)).toEqual(["a.png", "mine.png", "theirs.png"]);
  });

  it("keeps a file one side removed when the other changed it, and mine when both changed it", () => {
    const base = note("t", "", [file("a.png", "1"), file("b.png", "1"), file("c.png", "1")]);
    const mine = note("t", "", [file("a.png", "mine"), file("c.png", "mine")]);
    const theirs = note("t", "", [file("b.png", "theirs"), file("c.png", "theirs")]);
    const { text, clashes } = mergeNote(base, mine, theirs);
    expect(text.files.map((f) => `${f.name} ${f.sha256}`)).toEqual(["a.png mine", "c.png mine", "b.png theirs"]);
    // Each is one: changed by both, or by one and taken out by the other.
    expect(clashes).toBe(3);
  });

  it("takes their newer file when I left it alone", () => {
    const base = note("t", "", [file("a.png", "1")]);
    expect(mergeNote(base, base, note("t", "x", [file("a.png", "2")])).text.files[0]?.sha256).toBe("2");
    expect(mergeNote(base, note("t", "y", base.files), note("t", "", [file("a.png", "2")])).text.files[0]?.sha256).toBe("2");
  });
});

describe("lines both sides added at one place", () => {
  it("has a line both added once, and every other line of either", () => {
    expect(mergeLines("a", "a\nsame\nmine", "a\nsame\ntheirs").text).toBe("a\nsame\nmine\ntheirs");
    expect(mergeLines("a", "a\nmine\nsame", "a\ntheirs\nsame", true).text).toBe("a\nmine\ntheirs\nsame");
    expect(mergeLines("a", "a\nx\n\ny", "a\nz").text).toBe("a\nx\n\ny\nz");
  });

  it("known case: has it twice when they also changed the line next to it, for it may be a second one", () => {
    expect(mergeLines("a\nb", "a\nsame\nb", "a changed\nsame\nb").text).toBe("a changed\nsame\nsame\nb");
  });

  it("has a line of a save that arrived once, also where one side changed the line next to it", () => {
    const merged = (mine: string, theirs: string) => mergeLines("a\nb", mine, theirs, false, "a\nnew\nb").text;
    expect(merged("a\nnew\nb", "a\nnew\nb!")).toBe("a\nnew\nb!");
    expect(merged("a\nnew\nb!", "a\nnew\nb")).toBe("a\nnew\nb!");
    expect(merged("a\nnew\nb", "a!\nnew\nb")).toBe("a!\nnew\nb");
    expect(merged("a!\nnew\nb", "a\nnew\nb")).toBe("a!\nnew\nb");
  });

  it("keeps a line that is not just the one that arrived", () => {
    // Typed after that save; at another place; taken out by them.
    expect(mergeLines("a\nb", "a\nnew\nmore\nb", "a\nnew\nb!", false, "a\nnew\nb").text).toBe("a\nnew\nmore\nnew\nb!");
    expect(mergeLines("a\nb\nc", "a\nnew\nb\nc", "a\nb\nnew\nc!", false, "a\nnew\nb\nc").text).toBe("a\nnew\nb\nnew\nc!");
    expect(mergeLines("a\nb", "a\nnew\nb", "a\nb!", false, "a\nnew\nb").text).toBe("a\nnew\nb!");
  });

  it("keeps a line that arrived when its twin is in a clash", () => {
    for (const keepTheirs of [false, true]) {
      const { text } = mergeLines("a\nb\nc", "a\nnew\nb\nmine", "a\nnew\nB\nC", keepTheirs, "a\nnew\nb\nc");
      expect(text.split("\n")).toEqual(expect.arrayContaining(["new", "mine"]));
    }
  });

  it("keeps mine as they are when their lines after the one that arrived clash with one more change of mine", () => {
    // I took out b since; they took out c and b.
    expect(mergeLines("c\nb", "new\nc", "new", false, "new\nc\nb").text).toBe("new\nc");
  });

  it("keeps a line twice that both typed after the save that arrived: that save did not have it", () => {
    expect(mergeLines("a\nb\nc", "a\nsame\nb\nc\nnew", "a\nsame\nb!\nc\nnew", false, "a\nb\nc\nnew").text).toBe(
      "a\nsame\nsame\nb!\nc\nnew",
    );
  });

  it("keeps a line the other side wrote once more, when the save that arrived had moved that line", () => {
    // I moved milk up. They made milk and sugar of the line under it.
    expect(mergeLines("tea\nmilk", "milk\ntea", "milk\nmilk\nsugar", false, "milk\ntea").text).toBe("milk\nmilk\nsugar");
    expect(mergeLines("a\nb\nc\na", "a\na\nb\nc", "a\na\na\n\nc!", false, "a\na\nb\nc").text).toBe("a\na\na\n\nc!");
  });

  it("keeps the empty lines that part each side's paragraphs", () => {
    expect(mergeLines("a", "a\n\nmine", "a\n\ntheirs").text).toBe("a\n\nmine\n\ntheirs");
    expect(mergeLines("a", "a\n\nsame\n\nmine", "a\n\nsame\n\ntheirs").text).toBe("a\n\nsame\n\nmine\n\ntheirs");
  });
});

it("does not treat composing a title as a competing rename", () => {
  const base = note("Hòa", "text");
  const mine = note("Hòa".normalize("NFD"), "text");
  expect(sameText(base, mine)).toBe(true);
  expect(mergeNote(base, mine, note("New", "text")).text.title).toBe("New");
});
