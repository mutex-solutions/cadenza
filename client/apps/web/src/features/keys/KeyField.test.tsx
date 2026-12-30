import { cleanup, fireEvent, render } from "@testing-library/react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, it, vi } from "vitest";
import type { AskedField } from "@cadenza/app-state/keys/parts";
import { KeyField, type KeyFieldProps } from "./KeyField.tsx";

const KEY = "marker-key-9f3a";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const props = (kind: AskedField["kind"], change: Partial<KeyFieldProps> = {}): KeyFieldProps => ({
  field: { name: "f", kind, label: "Key" },
  index: 0,
  label: "Key",
  filled: false,
  emptied: 0,
  alone: true,
  onText: () => undefined,
  ...change,
});

function draw(kind: AskedField["kind"], canHide = true, change: Partial<KeyFieldProps> = {}) {
  vi.stubGlobal("CSS", { supports: (name: string, value: string) => canHide && name === "-webkit-text-security" && value === "disc" });
  const view = render(<KeyField {...props(kind, change)} />);
  return { ...view, input: view.container.querySelector("input")! };
}

it.each<[AskedField["kind"], string, string, boolean]>([
  ["username", "username", "username", false],
  ["password", "password", "current-password", true],
  ["otp", "one-time-code", "one-time-code", false],
  ["token", "field-0", "off", true],
  ["other", "field-0", "off", true],
])("a field for a %s can be found by a manager, is no password field, and is shut until it is touched", (kind, name, auto, secret) => {
  const { input } = draw(kind);
  expect([input.type, input.name, input.autocomplete, input.readOnly]).toEqual(["text", name, auto, true]);
  // The browser of these tests drops the style it doesn't know.
  expect(renderToStaticMarkup(<KeyField {...props(kind)} />).includes('style="-webkit-text-security:disc"')).toBe(secret);
  expect(input.labels?.[0]?.textContent).toBe("Key");
  expect([fireEvent.copy(input), fireEvent.cut(input), fireEvent.dragStart(input)]).toEqual([!secret, !secret, false]);
  const kept = ["spellcheck", "translate", "writingsuggestions", "autocapitalize", "autocorrect"].map((name) => input.getAttribute(name));
  expect(kept).toEqual(["false", "no", "false", "off", "off"]);
});

it("uses a password field where the browser cannot hide other text", () => {
  expect(draw("password", false).input.type).toBe("password");
  cleanup();
  expect(draw("username", false).input.type).toBe("text");
});

it("opens in the moment it is touched", () => {
  for (const touch of [fireEvent.focus, fireEvent.pointerDown, fireEvent.dragOver]) {
    const { input, rerender } = draw("password");
    touch(input);
    expect(input.readOnly).toBe(false);
    rerender(<KeyField {...props("password", { filled: true })} />);
    expect(input.readOnly).toBe(false);
    cleanup();
  }
});

it("refuses several lines, pasted or dropped, and is empty then", () => {
  const onText = vi.fn();
  const { input } = draw("token", true, { onText });
  input.value = "before";
  const lines = { getData: () => `${KEY}\nsecond` };
  expect(fireEvent.paste(input, { clipboardData: lines })).toBe(false);
  expect(input.value).toBe("");
  expect(onText).toHaveBeenLastCalledWith(`${KEY}\nsecond`);
  expect(fireEvent.drop(input, { dataTransfer: lines })).toBe(false);
  // The line break a copied key ends with is fine.
  expect(fireEvent.paste(input, { clipboardData: { getData: () => `${KEY}\n` } })).toBe(true);
});

it("has nothing of what was typed in the markup, and is emptied when it was given", () => {
  const onText = vi.fn();
  const { input, container, rerender } = draw("token", true, { onText });
  fireEvent.input(input, { target: { value: KEY } });
  expect(onText).toHaveBeenLastCalledWith(KEY);
  rerender(<KeyField {...props("token", { filled: true })} />);
  expect(input.value).toBe(KEY);
  expect(container.innerHTML).not.toContain(KEY);
  rerender(<KeyField {...props("token", { filled: false })} />);
  expect(input.value).toBe("");
});

it("is a new field once it was emptied, still with the focus, so that Undo has nothing to bring back", () => {
  const { input, container, rerender } = draw("token", true);
  input.focus();
  fireEvent.input(input, { target: { value: KEY } });
  rerender(<KeyField {...props("token", { filled: false, emptied: 1 })} />);
  const now = container.querySelector("input")!;
  expect([now === input, input.value, now.value, document.activeElement === now]).toEqual([false, "", "", true]);
  // One goes on typing where one was.
  expect(now.readOnly).toBe(false);
});

it.each<AskedField["kind"]>(["username", "password", "otp", "token", "other"])(
  "keeps a %s out of what a browser writes down to open its tabs again, for as long as something stands in it",
  (kind) => {
    const { input, rerender } = draw(kind);
    const empty = input.autocomplete;
    rerender(<KeyField {...props(kind, { filled: true })} />);
    expect(input.autocomplete).toBe("off");
    // Emptied, a manager can find it again.
    rerender(<KeyField {...props(kind, { filled: false })} />);
    expect(input.autocomplete).toBe(empty);
  },
);

it("holds nothing any more once it is taken away", () => {
  const { input, unmount } = draw("token");
  fireEvent.input(input, { target: { value: KEY } });
  unmount();
  expect(input.value).toBe("");
});

it("sends a phone's keyboard to the next field, and says what to know about this one", () => {
  const { input, container } = draw("otp", true, { hint: "Answer before 14:38." });
  expect(input.getAttribute("enterkeyhint")).toBe("next");
  const [hint = ""] = input.getAttribute("aria-describedby")?.split(" ") ?? [];
  expect(container.querySelector(`#${hint}`)?.textContent).toBe("Answer before 14:38.");
});

it("says what is wrong beside the field it is about", () => {
  const { input, container, rerender } = draw("token", true, { note: "lines" });
  const said = () => container.querySelector(`#${input.getAttribute("aria-describedby")}`)?.textContent;
  expect(said()).toBe("Keys with several lines don’t work yet.");
  rerender(<KeyField {...props("password", { note: "lines", alone: false })} />);
  expect(said()).toBe("One line only.");
  rerender(<KeyField {...props("password", { note: "short" })} />);
  expect(said()).toBe("Too short.");
});
