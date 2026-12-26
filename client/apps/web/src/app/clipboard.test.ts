import { afterEach, describe, expect, it, vi } from "vitest";
import { copyKeysHint, copyText, selectText } from "./clipboard.ts";

function setClipboard(value: unknown) {
  Object.defineProperty(navigator, "clipboard", { value, configurable: true });
}

/** Stands in for the browser's copy command, noting what was selected when it ran. */
function fakeCopyCommand(result: boolean | (() => boolean)) {
  const seen: { text?: string; inDialog?: boolean } = {};
  const exec = vi.fn((command: string) => {
    const el = document.activeElement as HTMLTextAreaElement;
    seen.text = command === "copy" ? el.value : undefined;
    seen.inDialog = el.closest('[aria-modal="true"]') !== null;
    return typeof result === "function" ? result() : result;
  });
  Object.defineProperty(document, "execCommand", { value: exec, configurable: true });
  return { exec, seen };
}

afterEach(() => {
  document.body.innerHTML = "";
  Reflect.deleteProperty(document, "execCommand");
  vi.unstubAllGlobals();
});

describe("copyText", () => {
  it("uses the Clipboard API when the page has one", async () => {
    const writeText = vi.fn(async () => {});
    setClipboard({ writeText });
    const { exec } = fakeCopyCommand(true);
    expect(await copyText("https://c.test/a/t_1")).toBe(true);
    expect(writeText).toHaveBeenCalledWith("https://c.test/a/t_1");
    expect(exec).not.toHaveBeenCalled();
  });
  it("copies from a hidden selection on a plain-HTTP page, then puts focus back", async () => {
    setClipboard(undefined);
    const button = document.body.appendChild(document.createElement("button"));
    button.focus();
    const { seen } = fakeCopyCommand(true);
    expect(await copyText("http://192.168.1.5:7380/a/t_1")).toBe(true);
    expect(seen.text).toBe("http://192.168.1.5:7380/a/t_1");
    expect(document.querySelector("textarea")).toBeNull();
    expect(document.activeElement).toBe(button);
  });
  it("falls back when the browser refuses the Clipboard API", async () => {
    setClipboard({ writeText: vi.fn(async () => Promise.reject(new Error("denied"))) });
    const { seen } = fakeCopyCommand(true);
    expect(await copyText("x")).toBe(true);
    expect(seen.text).toBe("x");
  });
  it("selects inside an open dialog, which keeps focus to itself", async () => {
    setClipboard(undefined);
    document.body.innerHTML = '<div role="dialog" aria-modal="true"><button>Copy</button></div>';
    const { seen } = fakeCopyCommand(true);
    expect(await copyText("x")).toBe(true);
    expect(seen.inDialog).toBe(true);
    expect(document.querySelector("textarea")).toBeNull();
  });
  it("says so when nothing can copy", async () => {
    setClipboard(undefined);
    fakeCopyCommand(false);
    expect(await copyText("x")).toBe(false);
    fakeCopyCommand(() => {
      throw new Error("no copy command");
    });
    expect(await copyText("x")).toBe(false);
    expect(document.querySelector("textarea")).toBeNull();
  });
});

describe("when nothing can copy", () => {
  it("selects a field or any element's text", () => {
    const input = document.body.appendChild(document.createElement("input"));
    input.value = "https://c.test/a/t_1";
    selectText(input);
    expect(document.activeElement).toBe(input);
    expect(input.selectionEnd).toBe(input.value.length);
    const code = document.body.appendChild(document.createElement("code"));
    code.textContent = "abcd-efgh";
    selectText(code);
    expect(String(getSelection())).toBe("abcd-efgh");
  });
  it("names the keys for the device", () => {
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (X11; Linux x86_64)" });
    expect(copyKeysHint()).toBe("Press Ctrl+C to copy.");
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)" });
    expect(copyKeysHint()).toBe("Press ⌘C to copy.");
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    expect(copyKeysHint()).toBe("Touch and hold the selection, then tap Copy.");
  });
});
