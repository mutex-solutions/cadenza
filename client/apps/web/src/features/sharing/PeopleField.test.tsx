import { createRef } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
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
  expect(field.placeholder).toBe("Add @handles or emails");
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

it("scrolls to the end of the boxes when some are added, not when one is removed", () => {
  const height = vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockReturnValue(500);
  try {
    const { field, type } = show();
    const box = field.closest(".people-box")!;
    type("mai, bao,");
    expect(box.scrollTop).toBe(500);
    box.scrollTop = 0;
    fireEvent.click(screen.getByRole("button", { name: "Remove mai" }));
    expect(box.scrollTop).toBe(0);
  } finally {
    height.mockRestore();
  }
});
