import { expect, it, jest } from "@jest/globals";
import { AccessibilityInfo, StyleSheet } from "react-native";
import { act, fireEvent, screen } from "@testing-library/react-native";
import { PeopleList } from "@cadenza/app-state";
import { colorsFor } from "../../lib/palette";
import { renderInApp } from "../../test/artifact";
import { textAt } from "../../test/textSize";
import { PeopleField } from "./PeopleField";

/** Knows nothing of emails or copies: a person is anything without "!". */
async function show() {
  const people = new PeopleList((typed) => (typed.includes("!") ? { name: typed, wrong: "No ! please" } : { name: typed }));
  const onSubmit = jest.fn();
  await renderInApp(<PeopleField people={people} label="Who" onSubmit={onSubmit} />);
  const field = () => screen.getByLabelText("Who");
  const type = (text: string) => fireEvent.changeText(field(), text);
  const enter = () => fireEvent(field(), "submitEditing");
  const backspace = () => fireEvent(field(), "keyPress", { nativeEvent: { key: "Backspace" } });
  return { onSubmit, field, type, enter, backspace, names: () => people.getState().boxes.map((b) => b.name) };
}

it("makes a box at Return, and in the empty field Return is the form's", async () => {
  textAt(1);
  const s = await show();
  await s.type("mai");
  await s.enter();
  expect(s.names()).toEqual(["mai"]);
  expect(s.onSubmit).not.toHaveBeenCalled();
  expect([s.field().props.value, s.field().props.placeholder, s.field().props.submitBehavior]).toEqual(["", "Add more", "submit"]);
  await s.enter();
  expect(s.onSubmit).toHaveBeenCalledTimes(1);
});

it("makes boxes of a list pasted at once, and says it to a screen reader", async () => {
  const say = jest.spyOn(AccessibilityInfo, "announceForAccessibility").mockImplementation(() => undefined);
  const s = await show();
  await s.type("a@x.com b@x.com");
  expect(s.names()).toEqual(["a@x.com", "b@x.com"]);
  expect(say).toHaveBeenLastCalledWith("a@x.com added. b@x.com added. 2 people.");
  await fireEvent.press(screen.getByRole("button", { name: "Remove a@x.com" }));
  expect(say).toHaveBeenLastCalledWith("a@x.com removed. 1 person.");
  say.mockRestore();
});

it("replaces what was selected with a pasted list, and keeps what was typed before one", async () => {
  const select = (field: ReturnType<typeof screen.getByLabelText>, start: number, end: number) =>
    fireEvent(field, "selectionChange", { nativeEvent: { selection: { start, end } } });
  // Android tells the new cursor after the text, iOS before it.
  for (const cursorFirst of [false, true]) {
    const s = await show();
    await s.type("@alex");
    await select(s.field(), 0, 5);
    if (cursorFirst) await select(s.field(), 16, 16);
    await s.type("@alexander, @bao");
    expect([s.names(), s.field().props.value]).toEqual([["@alexander", "@bao"], ""]);
    await s.type("@chi");
    await select(s.field(), 4, 4);
    if (cursorFirst) await select(s.field(), 14, 14);
    await s.type("@chi@dan, @lan");
    expect(s.names()).toEqual(["@alexander", "@bao", "@chi", "@dan", "@lan"]);
    await screen.unmount();
  }
});

it("removes the last box with Backspace, only in the empty field", async () => {
  const s = await show();
  await s.type("mai, bao, x");
  await s.type("x");
  await s.backspace();
  expect(s.names()).toHaveLength(3);
  await s.type("");
  await s.backspace();
  expect(s.names()).toEqual(["mai", "bao"]);
});

it("shows why one is wrong, and puts it back to be corrected", async () => {
  const s = await show();
  await s.type("mai, b!o,");
  expect(screen.queryByRole("button", { name: /^mai/ })).toBeNull();
  await fireEvent.press(screen.getByRole("button", { name: "b!o, No ! please" }));
  expect([s.field().props.value, s.names()]).toEqual(["b!o", ["mai"]]);
});

it("lets only the box with a reason grow, so the field is as high as its rows", async () => {
  const s = await show();
  await s.type("mai, b!o,");
  const grows = (name: string) => StyleSheet.flatten(screen.getByLabelText(name).props.style).flexGrow;
  expect([grows("mai"), grows("b!o, No ! please")]).toEqual([undefined, 1]);
});

it("is on the sheet's own colour with an edge you can see, so it doesn't look like the grey Send under it", async () => {
  await show();
  const { sheet, edge } = colorsFor("light", null).colors;
  expect(screen.getByTestId("people")).toHaveStyle({ backgroundColor: sheet, borderColor: edge });
});

it("says what goes in it above the field with large text, where a placeholder is cut", async () => {
  textAt(2);
  const s = await show();
  expect(screen.getByText("@name or email", { includeHiddenElements: true })).toBeTruthy();
  expect(s.field().props.placeholder).toBeUndefined();
  await s.type("mai,");
  expect(screen.getByText("@name or email", { includeHiddenElements: true })).toBeTruthy();
});

it("says which server an @name is on when it is another one, not for an email", async () => {
  const people = new PeopleList((name) => ({ name }));
  await renderInApp(<PeopleField people={people} on="Mutex" label="Who" onSubmit={() => undefined} />);
  await act(() => void people.paste("@reader.8339, mai@example.com"));
  expect(screen.getByText("@reader.8339 on Mutex")).toBeTruthy();
  expect(screen.getByLabelText("@reader.8339 on Mutex")).toBeTruthy();
  expect(screen.getByText("mai@example.com")).toBeTruthy();
});
