import { describe, expect, it } from "vitest";
import { changesBetween } from "../version.ts";
import { TextCopy, type ToHost, applyChanges, fontFaceCss, fromHardwareKeyboard, readToPage, rootSize } from "./bridge.ts";

describe("the app's copy of the text", () => {
  it("follows the page change by change", () => {
    const copy = new TextCopy();
    const texts = ["# Tiêu đề\n", "# Tiêu đề\n- [ ] một", "# Tiêu đề\n- [x] một\n\nhai 👍", ""];
    expect(copy.take({ type: "text", count: 0, text: texts[0]! })).toBe(true);
    for (let i = 1; i < texts.length; i++) {
      const changes = changesBetween(texts[i - 1]!, texts[i]!);
      expect(copy.take({ type: "change", count: i, changes, length: texts[i]!.length, fromVersion: false, composing: false })).toBe(true);
      expect(copy.text).toBe(texts[i]);
    }
  });

  it("refuses a change after a lost one, and is right again after the whole text", () => {
    const copy = new TextCopy();
    copy.take({ type: "text", count: 0, text: "a" });
    const late: Extract<ToHost, { type: "change" }> = {
      type: "change",
      count: 2,
      changes: [{ from: 2, to: 2, insert: "c" }],
      length: 3,
      fromVersion: false,
      composing: false,
    };
    expect(copy.take(late)).toBe(false);
    expect(copy.text).toBe("a");
    expect(copy.take({ type: "text", count: 2, text: "abc" })).toBe(true);
    expect(copy.take({ ...late, count: 3, changes: [{ from: 3, to: 3, insert: "d" }], length: 4 })).toBe(true);
    expect(copy.text).toBe("abcd");
  });

  it("refuses a change that does not give the length the page has", () => {
    const copy = new TextCopy();
    copy.take({ type: "text", count: 0, text: "abc" });
    expect(
      copy.take({ type: "change", count: 1, changes: [{ from: 3, to: 3, insert: "d" }], length: 9, fromVersion: false, composing: false }),
    ).toBe(false);
    expect(copy.text).toBe("abc");
  });
});

describe("messages", () => {
  it("apply changes in order", () => {
    expect(
      applyChanges("one two three", [
        { from: 0, to: 3, insert: "1" },
        { from: 8, to: 13, insert: "3" },
      ]),
    ).toBe("1 two 3");
  });

  it("are read only when they are one of ours", () => {
    expect(readToPage({ type: "do", action: "undo" })).toEqual({ type: "do", action: "undo" });
    expect(readToPage({ type: "eval", code: "x" })).toBeNull();
    expect(readToPage("open")).toBeNull();
    expect(readToPage({ type: "toString" })).toBeNull();
    expect(readToPage(null)).toBeNull();
  });

  it("are dropped when a part they need is missing or of the wrong kind", () => {
    const broken = [
      { type: "open" },
      { type: "open", text: "a", pictures: { "a.png": 1 } },
      { type: "apply", id: 1, text: "a" },
      { type: "look" },
      { type: "readOnly" },
      { type: "vim", on: "yes" },
      { type: "pictures" },
      { type: "select", from: -1 },
      { type: "insert", text: null },
      { type: "picture" },
      { type: "do" },
    ];
    for (const message of broken) expect(readToPage(message), JSON.stringify(message)).toBeNull();
    for (const message of [{ type: "open", text: "" }, { type: "select", from: 0 }, { type: "picture", name: "a.png" }, { type: "text" }])
      expect(readToPage(message)).toEqual(message);
  });
});

describe("the app's fonts in the page", () => {
  it("gives each font file under the names the theme asks for", () => {
    const css = fontFaceCss([
      { family: "Geist Mono", weight: 400, data: "AAEC" },
      { family: "Geist", weight: 700, data: "AAECAw==" },
    ]);
    expect(css).toBe(
      '@font-face{font-family:"Geist Mono";font-weight:400;src:url(data:font/ttf;base64,AAEC)}' +
        '@font-face{font-family:"Geist Mono Variable";font-weight:400;src:url(data:font/ttf;base64,AAEC)}' +
        '@font-face{font-family:"Geist";font-weight:700;src:url(data:font/ttf;base64,AAECAw==)}' +
        '@font-face{font-family:"Geist Variable";font-weight:700;src:url(data:font/ttf;base64,AAECAw==)}',
    );
  });

  it("leaves out what could write other rules into the page", () => {
    expect(fontFaceCss([{ family: 'x";}body{display:none}', weight: 400, data: "AAEC" }])).toBe("");
    expect(fontFaceCss([{ family: "Geist", weight: 400, data: "AA)}body{display:none}" }])).toBe("");
    expect(fontFaceCss([{ family: "Geist", weight: 450 as 400, data: "AAEC" }])).toBe("");
  });
});

describe("a keyboard with real keys", () => {
  it("is known by a key that has a name", () => {
    expect(fromHardwareKeyboard({ key: "a", code: "KeyA" })).toBe(true);
    expect(fromHardwareKeyboard({ key: "Escape", code: "Escape" })).toBe(true);
  });

  it("is not the keyboard on the screen", () => {
    expect(fromHardwareKeyboard({ key: "Unidentified", code: "" })).toBe(false);
    expect(fromHardwareKeyboard({ key: "Process", code: "KeyA" })).toBe(false);
    expect(fromHardwareKeyboard({ key: "a", code: "KeyA", isComposing: true })).toBe(false);
    expect(fromHardwareKeyboard({ key: "Enter", code: "Enter" })).toBe(false);
    expect(fromHardwareKeyboard({ key: "Backspace", code: "Backspace" })).toBe(false);
  });
});

it("the text can be four times its size, as an iPhone's largest asks, and no word of the app breaks it", () => {
  expect([1, 1.3 * 3.1, 9, 0, NaN].map(rootSize)).toEqual(["100%", "400%", "400%", "100%", "100%"]);
});
