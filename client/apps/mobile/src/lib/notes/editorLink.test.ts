import { describe, expect, it, vi } from "vitest";
import type { ToHost, ToPage } from "@cadenza/note-editor/phone";
import { EditorLink, toPageScript } from "./editorLink";

function page() {
  const sent: ToPage[] = [];
  const events = { onText: vi.fn(), onShown: vi.fn(), onVimCommand: vi.fn(), onHardwareKeyboard: vi.fn(), onSelection: vi.fn() };
  const link = new EditorLink((m) => sent.push(m), events);
  const say = (m: ToHost) => link.receive(JSON.stringify(m));
  /** The page starts and shows what the app opened. */
  const start = () => {
    say({ type: "ready" });
    const open = sent.findLast((m) => m.type === "open");
    if (open?.type === "open") say({ type: "text", count: 0, text: open.text });
  };
  return { link, sent, events, say, start };
}

describe("the app's talk with the editor's page", () => {
  it("opens the note once the page is ready, after its look and fonts", () => {
    const p = page();
    p.link.look({ mode: "dark" });
    p.link.fonts([{ family: "Geist", weight: 400, data: "AAEC" }]);
    p.link.open({ text: "Title\nBody" });
    expect(p.sent).toEqual([]);
    p.start();
    expect(p.sent.map((m) => m.type)).toEqual(["look", "fonts", "open"]);
    expect(p.sent[2]).toMatchObject({ text: "Title\nBody", titleLine: true });
    expect(p.events.onShown).toHaveBeenCalledTimes(1);
    expect(p.link.text).toBe("Title\nBody");
  });

  it("follows the typing change by change", () => {
    const p = page();
    p.link.open({ text: "a" });
    p.start();
    p.say({ type: "change", count: 1, changes: [{ from: 1, to: 1, insert: "b" }], length: 2, fromVersion: false, composing: true });
    expect(p.link.text).toBe("ab");
    expect(p.events.onText).toHaveBeenLastCalledWith("ab", { typed: true, composing: true });
  });

  it("drops a message that doesn't carry what its kind needs", () => {
    const p = page();
    const onMention = vi.fn();
    Object.assign(p.events, { onMention });
    p.link.open({ text: "a" });
    p.start();
    const bad = [
      { type: "text", count: 1, text: { length: 1 } },
      { type: "text", text: "b" },
      { type: "change", count: 1, changes: "b", length: 1 },
      { type: "change", count: 1, changes: [{ from: 0, to: 1, insert: 5 }], length: 1 },
      { type: "selection", selection: "all" },
      { type: "mention", handle: "../../settings" },
      { type: "constructor" },
    ];
    const asked = p.sent.length;
    for (const m of bad) p.link.receive(JSON.stringify(m));
    expect([p.link.text, p.sent.length]).toEqual(["a", asked]);
    for (const heard of [p.events.onText, p.events.onSelection, onMention]) expect(heard).not.toHaveBeenCalled();
    p.link.receive(JSON.stringify({ type: "mention", handle: "minh.anh" }));
    expect(onMention).toHaveBeenCalledWith("minh.anh");
  });

  it("asks for the whole text when a change was lost, and tells nobody the wrong text", () => {
    const p = page();
    p.link.open({ text: "a" });
    p.start();
    p.say({ type: "change", count: 2, changes: [{ from: 2, to: 2, insert: "c" }], length: 3, fromVersion: false, composing: false });
    expect(p.events.onText).not.toHaveBeenCalled();
    expect(p.sent.at(-1)).toEqual({ type: "text" });
    p.say({ type: "text", count: 2, text: "abc" });
    expect(p.events.onText).toHaveBeenLastCalledWith("abc", { typed: true, composing: false });
  });

  it("brings in another version only over the text it was made from", async () => {
    const p = page();
    p.link.open({ text: "one\ntwo" });
    p.start();
    const applied = p.link.apply("one\nTWO", "one\ntwo");
    const sent = p.sent.at(-1);
    expect(sent).toMatchObject({ type: "apply", text: "one\nTWO", count: 0 });
    p.say({ type: "change", count: 1, changes: [{ from: 4, to: 7, insert: "TWO" }], length: 7, fromVersion: true, composing: false });
    p.say({ type: "applied", id: (sent as { id: number }).id, applied: true });
    expect(await applied).toBe(true);
    expect(p.events.onText).toHaveBeenLastCalledWith("one\nTWO", { typed: false, composing: false });
    // The person typed on meanwhile: the app's `from` is not the page's text.
    expect(await p.link.apply("x", "one\ntwo")).toBe(false);
    expect(p.sent.at(-1)).toBe(sent);
  });

  it("opens the note again when the system threw the page away, and no version waits for the old page", async () => {
    const p = page();
    p.link.pictures({ "a.png": "data:image/png;base64,AA" });
    p.link.open({ text: "one" });
    p.start();
    p.say({ type: "change", count: 1, changes: [{ from: 3, to: 3, insert: "!" }], length: 4, fromVersion: false, composing: false });
    const waiting = p.link.apply("two", "one!");
    p.say({ type: "ready" });
    expect(await waiting).toBe(false);
    expect(p.sent.slice(-2).map((m) => m.type)).toEqual(["pictures", "open"]);
    expect(p.sent.at(-1)).toMatchObject({ text: "one!" });
    expect(p.link.text).toBeUndefined();
  });

  it("gives the pictures again with another text, which the page would forget them for", () => {
    const p = page();
    p.link.pictures({ "a.png": "data:image/png;base64,AA" });
    p.link.open({ text: "one" });
    p.start();
    p.link.open({ text: "two" });
    expect(p.sent.at(-1)).toMatchObject({ type: "open", text: "two", pictures: { "a.png": "data:image/png;base64,AA" } });
  });

  it("opens with the other version when it arrives before the page shows the note", async () => {
    const p = page();
    p.link.open({ text: "from the file" });
    expect(await p.link.apply("from the server", "from the file")).toBe(true);
    expect(await p.link.apply("x", "not what waits")).toBe(false);
    p.start();
    expect(p.link.text).toBe("from the server");
  });

  it("takes nothing that is not one of the page's messages", () => {
    const p = page();
    p.link.open({ text: "a" });
    p.start();
    p.link.receive("not json");
    p.link.receive(JSON.stringify({ type: "open", text: "x" }));
    p.link.receive(JSON.stringify({ type: "vimCommand", command: "rm" }));
    p.link.receive("x".repeat(700_001));
    expect(p.link.text).toBe("a");
    expect(p.events.onVimCommand).not.toHaveBeenCalled();
    p.say({ type: "vimCommand", command: "save" });
    p.say({ type: "hardwareKeyboard" });
    expect(p.events.onVimCommand).toHaveBeenCalledWith("save");
    expect(p.events.onHardwareKeyboard).toHaveBeenCalled();
  });

  it("does nothing in a page that shows no note yet", () => {
    const p = page();
    p.link.act("tick");
    p.link.picture("a.png");
    expect(p.sent).toEqual([]);
    p.link.open({ text: "a" });
    p.link.readOnly(true);
    p.start();
    expect(p.sent.at(-1)).toMatchObject({ type: "open", readOnly: true });
    p.link.act("tick");
    expect(p.sent.at(-1)).toEqual({ type: "do", action: "tick" });
  });
});

describe("the script for the page", () => {
  it("can't end the script or its line", () => {
    const js = toPageScript({ type: "insert", text: "</script>\u2028\u2029" });
    expect(js).not.toContain("</script>");
    expect(js).not.toMatch(/[\u2028\u2029]/);
    expect(js.startsWith("window.CadenzaNoteEditor&&window.CadenzaNoteEditor.receive({")).toBe(true);
  });
});
