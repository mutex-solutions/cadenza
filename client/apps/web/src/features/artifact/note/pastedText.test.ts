import { describe, expect, it } from "vitest";
import type { NoteEditor } from "@cadenza/note-editor";
import { read, withLinks } from "./pastedHtml.ts";
import { clipOf, pasteClip } from "./pastedText.ts";

const ways = ['style="color:red; display : none"', 'style="visibility:hidden"', "hidden", 'aria-hidden="true"'];

/** Pastes where "|" stands in the note, and gives its text afterwards; "plain" when the editor pastes the plain words itself. */
function pasted(html: string, plain?: string, note = "Title\n|", titled = true) {
  const data = new DataTransfer();
  data.setData("text/html", html);
  if (plain !== undefined) data.setData("text/plain", plain);
  const at = note.indexOf("|");
  const before = note.slice(0, at);
  const after = note.slice(at + 1);
  let text = "plain";
  const editor = {
    text: () => before + after,
    selection: () => ({ from: at, to: at, task: null }),
    insert: (words: string) => (text = before + words + after),
  } as unknown as NoteEditor;
  const clip = clipOf(data);
  if (clip) pasteClip(editor, clip, titled);
  return { text };
}
const body = (html: string, plain?: string) => pasted(html, plain).text.replace(/^Title\n/, "");
const a = (words: string, to = "https://x.test/") => `<a href="${to}">${words}</a>`;

describe("a link among pasted words", () => {
  it("lands on its own words, not on the same ones before it", () => {
    expect(body(`<p>here or ${a("here")}</p>`, "here or here")).toBe("here or [here](https://x.test/)");
  });
  it("leaves every other letter of the plain words as it is, also where a list's signs stand only there", () => {
    const html = `<ul><li>one ${a("two")}</li><li>${a("three")}</li></ul><p>\u00a0end</p>`;
    expect(body(html, "  • one two\r\n  • three\r\n\r\n end  ")).toBe(
      "  • one [two](https://x.test/)\n  • [three](https://x.test/)\n\n end  ",
    );
  });
  it("is found though the page shows it in capitals", () => {
    expect(body(a("menu"), "MENU")).toBe("[MENU](https://x.test/)");
  });
  it("around several lines has its address on the first", () => {
    expect(body(a("<h3>Head</h3><p>Words</p>"), "Head\n\nWords")).toBe("[Head](https://x.test/)\n\nWords");
  });
  it("keeps brackets in its words and its address in one piece", () => {
    expect(body(a("a [1]", "https://x.test/a b(c)"), "a [1]")).toBe("[a \\[1\\]](https://x.test/a%20b%28c%29)");
  });
  it.each([
    ["the plain words have the address", a("x.test"), "x.test (https://x.test/)"],
    ["the plain words are Markdown", a("guide"), "[guide](https://x.test/)"],
    ["it is code", `<pre>f(${a("Reader")})</pre>`, "f(Reader)"],
    ["it opens something else", a("a", "javascript:x()") + a("b", "file:///x") + a("c", "data:text/html,x") + a("d", "/x"), "abcd"],
    ["the words are cells of Excel", `<meta name=ProgId content=Excel.Sheet><td>${a("a")}</td>`, "a\tb"],
    ["the words are cells of Google Sheets", `<google-sheets-html-origin><td>${a("a")}</td>`, "a\tb"],
  ])("changes nothing when %s", (_, html, plain) => {
    expect(body(html, plain)).toBe("plain");
  });
  it("stays plain in code and in the title, which are no Markdown", () => {
    expect(pasted(a("here"), "here", "T\n```\n|\n```").text).toBe("plain");
    expect(pasted(a("here"), undefined, "T\n```\n|\n```").text).toBe("T\n```\nhere\n```");
    expect(pasted(a("one") + "<br>" + a("two"), "one\ntwo", "|\n").text).toBe("one\n[two](https://x.test/)\n");
    expect(pasted(a("one") + "<br>" + a("two"), undefined, "|\n").text).toBe("one\n[two](https://x.test/)\n");
    expect(pasted(a("one"), "one", "|", false).text).toBe("[one](https://x.test/)");
  });
});

describe("a link whose words are an address themselves", () => {
  const evil = "https://y.test/login";
  it.each([
    ["https://x.test/login", evil, `https://x.test/login (${evil})`],
    ["Go to https://x.test.", evil, `Go to https://x.test. (${evil})`],
    ["www.x.test", evil, `www.x.test (${evil})`],
    ["x.test/login", evil, `x.test/login (${evil})`],
    ["https://y.test/a", evil, `https://y.test/a (${evil})`],
    ["https://x.test", "https://x.test@y.test/", "https://x.test (https://x.test@y.test/)"],
    ["me@x.test", "mailto:me@y.test", "me@x.test (mailto:me@y.test)"],
    ["me@x.test", evil, `me@x.test (${evil})`],
    ["Me@X.test", "mailto:me@x.test", "[Me@X.test](mailto:me@x.test)"],
    ["Me@X.test", "mailto:me@y.test", "Me@X.test (mailto:me@y.test)"],
    ["me@x.test", "mailto:me@x.test?subject=a", "[me@x.test](mailto:me@x.test?subject=a)"],
    ["y.test/log…", evil, `[y.test/log…](${evil})`],
    ["http://www.y.test", evil, `[http://www.y.test](${evil})`],
    ["README.md", evil, `[README.md](${evil})`],
  ])("%s, which leads to %s", (words, to, want) => {
    expect(body(`<p>${a(words, to)}</p>`, words)).toBe(want);
    expect(body(`<p>${a(words, to)}</p>`)).toBe(want);
  });
  it.each(["https://x.test/a_(b)", "https://x.test/it's?a=1,2"])("stays as it is when it leads there: %s", (to) => {
    expect(body(`see ${a(to, to)}.`, `see ${to}.`)).toBe("plain");
    expect(body(`see ${a("this", to)}`, `see [this](${to})`)).toBe("plain");
  });
});

describe("what the page didn't show", () => {
  it.each(ways)("brings no link: %s", (way) => {
    for (const html of [`<a ${way} href="https://y.test/">Pay</a>`, `<div ${way}><p ${way}>${a("Pay", "https://y.test/")}</p></div>`]) {
      expect(body(`${html}<p>here</p>`, "Pay here")).toBe("plain");
      expect(body(`${html}<p>here</p>`)).not.toContain("y.test");
    }
  });
  it.each(ways.slice(0, 3))("doesn't take the place of the same words that it did show: %s", (way) => {
    expect(body(`<span ${way}>Pay</span>${a("Pay here")}`, "Pay here")).toBe("[Pay here](https://x.test/)");
  });
});

/** Puts HTML of n parts in, beside n parts of plain words if there are any. Reading the HTML is the browser's own work. */
const reading = (html: (n: number) => string, plain?: (n: number) => string) => (n: number) => {
  const { content } = Object.assign(document.createElement("template"), { innerHTML: html(n) });
  const words = plain?.(n);
  return () => (words === undefined ? read(content, true) : withLinks(words, content, 0));
};
const blanks = (n: number) => `a${" ".repeat(n)}b`;
const LENGTH = 1500;
const TIMES = 16;

describe("sixteen times as much to paste", () => {
  it.each<[string, (n: number) => () => unknown]>([
    ["blanks in a link", reading((n) => a(blanks(n)))],
    ["blanks in a link beside plain words", reading((n) => a(blanks(n)), blanks)],
    ["blanks in a cell", reading((n) => `<table><tr><td>${blanks(n)}</td><td>c</td></tr></table>`)],
    [
      "links",
      reading(
        (n) => a("go there").repeat(n),
        (n) => "go there https://y.test/ ".repeat(n),
      ),
    ],
    [
      "words that are nearly there",
      reading(
        (n) => `+${"-".repeat(n)}`,
        (n) => "-".repeat(n * 9),
      ),
    ],
    [
      "marks at the end of an address",
      reading(
        (n) => a(`https://y.test/${".".repeat(n)}-`),
        (n) => `https://y.test/${".".repeat(n)}-`,
      ),
    ],
    [
      "brackets in an address",
      reading(
        () => a("go"),
        (n) => `go https://y.test/${"(".repeat(n)}`,
      ),
    ],
    [
      "the beginnings of a tag",
      (n) => {
        const data = new DataTransfer();
        data.setData("text/html", "<meta ".repeat(n));
        data.setData("text/plain", "a");
        return () => clipOf(data);
      },
    ],
  ])("takes about sixteen times as long, and not its square: %s", (_, work) => {
    const took = (n: number) => {
      const run = work(n);
      const once = () => {
        const start = performance.now();
        run();
        return performance.now() - start;
      };
      return Math.min(...Array.from({ length: 5 }, once));
    };
    // Its square is 256.
    expect(took(LENGTH * TIMES) / took(LENGTH)).toBeLessThan(TIMES * 5);
  });
  it("isn't read at all beside plain words when the HTML is over 2 MB", () => {
    const long = `${a("here")}<!--${"-".repeat(2_000_000)}-->`;
    expect(body(long, "here")).toBe("plain");
    expect(body(long)).toBe("[here](https://x.test/)");
  });
});

describe("a table that comes only as HTML", () => {
  const table = (rows: number, columns: number) => `<table>${`<tr>${"<td><p>a|b</p></td>".repeat(columns)}</tr>`.repeat(rows)}</table>`;
  it("is Markdown when it is small, on lines of its own", () => {
    const want = "| a\\|b | a\\|b |\n| --- | --- |\n| a\\|b | a\\|b |";
    expect(pasted(table(2, 2), undefined, "T\nx|y").text).toBe(`T\nx\n\n${want}\n\ny`);
    expect(pasted(`<p>one</p>${table(2, 2)}<p>two</p>`).text).toBe(`Title\none\n\n${want}\n\ntwo`);
    expect(pasted(table(2, 2), undefined, "|\n").text).toBe(`\n${want}\n\n`);
  });
  it("keeps the cells of a larger one apart, and of one with cells over several rows", () => {
    expect(body(table(31, 2))).toBe(Array(31).fill("a|b\ta|b").join("\n"));
    expect(body(table(1, 9))).toBe(Array(9).fill("a|b").join("\t"));
    expect(body("<table><tr><td rowspan=2>a</td><td>b</td></tr><tr><td>c</td></tr></table>")).toBe("a\tb\nc");
  });
  it("fills up a row that has fewer cells, and keeps a link", () => {
    expect(body(`<table><tr><th colspan=2>a</th></tr><tr><td>${a("b")}</td><td>c</td></tr></table>`)).toBe(
      "| a |  |\n| --- | --- |\n| [b](https://x.test/) | c |\n",
    );
  });
  it("with tables in its cells lays out the page: only the inner ones are tables, however deep they are", () => {
    const inner = table(1, 2);
    expect(body(`<table><tr><td>one</td><td>${inner}</td></tr></table>`)).toBe("one\n\n| a\\|b | a\\|b |\n| --- | --- |\n");
  });
  it("in twelve others is read once, not once more for each of them", () => {
    const { content } = document.createElement("template");
    const cell = document.createElement("td");
    cell.append("one");
    let around: Element = cell;
    for (let i = 0; i < 12; i++) {
      const outer = document.createElement("table");
      if (i) outer.insertRow().insertCell().append(around);
      else outer.insertRow().append(cell);
      around = outer;
    }
    content.append(around);
    let times = 0;
    const words = cell.childNodes;
    Object.defineProperty(cell, "childNodes", { get: () => (times++, words) });
    expect(read(content, true)).toBe("one");
    // A table of one column is no table: its words are read again.
    expect(times).toBe(2);
  });
  it("that only lays out words gives the words", () => {
    expect(body("<table><tr><td><p>one</p><p>two</p></td></tr></table>")).toBe("one\n\ntwo");
  });
});
