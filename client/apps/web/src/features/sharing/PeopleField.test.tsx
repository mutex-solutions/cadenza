import { createRef } from "react";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { PeopleList } from "@cadenza/app-state";
import { PeopleField } from "./PeopleField.tsx";

/** Knows nothing of emails or copies: a person is anything without "!". */
function show() {
  const people = new PeopleList((typed) => (typed.includes("!") ? { name: typed, wrong: "No ! please" } : { name: typed }));
  const submit = vi.fn((e: { preventDefault: () => void }) => e.preventDefault());
  render(
    <form onSubmit={submit}>
      <PeopleField people={people} label="Who" input={createRef()} />
    </form>,
  );
  const field = screen.getByLabelText("Who") as HTMLInputElement;
  const type = (value: string) => fireEvent.change(field, { target: { value } });
  const names = () => people.getState().boxes.map((b) => b.name);
  return { people, submit, field, type, names };
}

it("makes a box at Enter, and leaves Enter in the empty field to the form", () => {
  const { field, type, names } = show();
  expect(field.placeholder).toBe("@name or email");
  type("mai");
  // True: the browser goes on and submits the form.
  expect(fireEvent.keyDown(field, { key: "Enter" })).toBe(false);
  expect(names()).toEqual(["mai"]);
  expect([field.value, field.placeholder]).toEqual(["", "Add more"]);
  expect(fireEvent.keyDown(field, { key: "Enter" })).toBe(true);
});

it("doesn't take the Enter that ends a word in an input method", () => {
  const { field, type, names } = show();
  type("mai");
  fireEvent.keyDown(field, { key: "Enter", isComposing: true });
  fireEvent.keyDown(field, { key: "Enter", keyCode: 229 });
  expect(names()).toEqual([]);
});

it("makes boxes of a pasted column, whose line breaks the field itself would drop, and leaves one address to the browser", () => {
  const { field, names } = show();
  const paste = (text: string) => fireEvent.paste(field, { clipboardData: { getData: () => text } });
  expect(paste("a@x.com\nb@x.com\n")).toBe(false);
  expect(names()).toEqual(["a@x.com", "b@x.com"]);
  expect(paste("c@x.com")).toBe(true);
  expect(names()).toHaveLength(2);
});

it("removes with a named button or Backspace in the empty field, not while the key is held, and stays in the field", () => {
  const { field, type, names } = show();
  type("mai, bao, chi,");
  expect(screen.getByRole("list", { name: "People added" }).children).toHaveLength(3);
  fireEvent.click(screen.getByRole("button", { name: "Remove mai" }));
  expect(document.activeElement).toBe(field);
  expect(screen.getByRole("status").textContent).toBe("mai removed. 2 people.");
  fireEvent.keyDown(field, { key: "Backspace", repeat: true });
  type("x");
  fireEvent.keyDown(field, { key: "Backspace" });
  expect(names()).toEqual(["bao", "chi"]);
  type("");
  fireEvent.keyDown(field, { key: "Backspace" });
  expect(names()).toEqual(["bao"]);
});

it("shows why one is wrong, and puts it back to be corrected", () => {
  const { field, type, names } = show();
  type("mai, b!o,");
  expect(screen.getByText("No ! please")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Change mai" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Change b!o" }));
  expect([field.value, names()]).toEqual(["b!o", ["mai"]]);
  expect(document.activeElement).toBe(field);
});

it("replaces the selected text with a pasted list", () => {
  const { field, type, names } = show();
  type("alex");
  field.setSelectionRange(0, 4);
  fireEvent.paste(field, { clipboardData: { getData: () => "mai, bao" } });
  expect([names(), field.value]).toEqual([["mai", "bao"], ""]);
});

it("doesn't send while Enter is still held down from adding somebody", () => {
  const { field, type } = show();
  type("mai");
  fireEvent.keyDown(field, { key: "Enter" });
  // False: the browser doesn't go on to submit the form.
  expect(fireEvent.keyDown(field, { key: "Enter", repeat: true })).toBe(false);
  expect(fireEvent.keyDown(field, { key: "Enter" })).toBe(true);
});

it("brings the input into view when people are added, not when one is removed", () => {
  const scroll = vi.fn();
  HTMLElement.prototype.scrollIntoView = scroll;
  try {
    const { field, type } = show();
    type("mai, bao,");
    expect(scroll.mock.contexts).toEqual([field]);
    fireEvent.click(screen.getByRole("button", { name: "Remove mai" }));
    expect(scroll).toHaveBeenCalledTimes(1);
  } finally {
    Reflect.deleteProperty(HTMLElement.prototype, "scrollIntoView");
  }
});

it("brings Send into view with a long list, and the input last, so it wins where both don't fit", () => {
  const scroll = vi.fn();
  HTMLElement.prototype.scrollIntoView = scroll;
  try {
    const people = new PeopleList((typed) => ({ name: typed }));
    render(
      <form>
        <PeopleField people={people} label="Email or @name" input={createRef()} />
        <button type="submit">Send</button>
      </form>,
    );
    act(() => people.type("mai, bao,"));
    expect(scroll.mock.contexts).toEqual([screen.getByRole("button", { name: "Send" }), screen.getByLabelText("Email or @name")]);
  } finally {
    Reflect.deleteProperty(HTMLElement.prototype, "scrollIntoView");
  }
});

it("says which server an @name is on when it is another one, not for an email", () => {
  const people = new PeopleList((name) => ({ name }));
  render(<PeopleField people={people} on="Mutex" label="Who" input={createRef()} />);
  act(() => void people.paste("@reader.8339, mai@example.com"));
  expect(screen.getAllByRole("listitem").map((li) => li.textContent)).toEqual(["@reader.8339 on Mutex", "mai@example.com"]);
});
