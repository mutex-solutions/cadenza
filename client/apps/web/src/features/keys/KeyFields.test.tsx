/** The fields of a card with several: which of them can be written to, by a browser as well. */
import { fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { gitHub, KeyStub } from "@cadenza/key-card/test/stub";
import { compared, enter, freshBrowser, hideTab, openKeys, USER } from "./test/open.tsx";

let stub: KeyStub;
beforeEach(async () => {
  freshBrowser();
  stub = new KeyStub();
  stub.computer();
  await compared();
});
afterEach(async () => {
  await hideTab(false);
  vi.restoreAllMocks();
});

const inputs = () => [...document.querySelectorAll("input")];
const shut = () => inputs().map((input) => input.readOnly);
const two = gitHub.fields ?? [];
const more = { name: "team", kind: "other", label: "Team" } as const;

it.each([
  ["two", two, [false, true], [true, false]],
  ["three", [...two, more], [false, true, true], [true, false, true]],
] as const)("touching one of %s fields opens that one alone, and emptied they are all shut again", async (_many, fields, first, second) => {
  await openKeys(stub, stub.ask({ ...gitHub, fields: [...fields] }).id);
  const none = fields.map(() => true);
  expect(shut()).toEqual(none);
  // Whoever leaves the tab leaves its field too. A field that keeps the focus stays open.
  fireEvent.blur(enter("Username “Username or email address”", USER));
  expect(shut()).toEqual(first);
  const start = Date.now();
  const now = vi.spyOn(Date, "now").mockReturnValue(start);
  await hideTab(true);
  now.mockReturnValue(start + 61_000);
  await hideTab(false);
  expect(screen.getByText("You were away for a minute, so the fields were emptied.")).toBeTruthy();
  expect([shut(), inputs().map((input) => input.value)]).toEqual([none, fields.map(() => "")]);
  fireEvent.pointerDown(inputs()[1]!);
  expect(shut()).toEqual(second);
});
