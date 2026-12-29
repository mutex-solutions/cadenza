import { act, fireEvent, screen, within } from "@testing-library/react";
import { Dialog } from "@cadenza/ui-web";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host } from "../sharing/fixtures.ts";
import { SendSection } from "../sharing/SendSection.tsx";
import { own } from "@cadenza/app-state/test/names";

const thu = { id: "o_1", handle: "thu.le", name: "Thu Lê", known: true };
const pham = { id: "o_2", handle: "thu", name: "Thu Phạm", known: true, was: "thu.pham", was_until: Date.now() + 30 * 86_400_000 };

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

async function show(
  mode = "known",
  hosts = [] as ReturnType<typeof host>[],
  find: () => object = () => ({ body: { people: [thu, pham] } }),
) {
  const s = makeServices({
    "GET /api/v1/people": () => ({ body: own({ handle: "long", suggested: undefined, people_field: mode }) }),
    "GET /api/v1/people/find": find,
    "GET /api/v1/share-hosts/h1/handle": () => ({ body: { handle: "long", server: "mutex.test" } }),
  });
  const close = vi.fn();
  renderWith(
    <Dialog title="Share" onClose={close}>
      <SendSection id="t_1" here={{ name: "Home", url: "http://c.test" }} data={{ hosts, copies: [] }} onDone={vi.fn()} />
    </Dialog>,
    s.services,
  );
  const field = screen.getByRole("combobox", { name: "Email or @name" }) as HTMLInputElement;
  act(() => field.focus());
  const rest = () => act(() => vi.advanceTimersByTimeAsync(300));
  const type = async (value: string) => {
    fireEvent.change(field, { target: { value } });
    await rest();
  };
  await rest();
  return { ...s, field, type, rest, close, finds: () => s.f.calls.filter((c) => c.url.includes("/people/find")).map((c) => c.url) };
}
const NOTE = "For anyone else, type their full @name or email.";
const COPY = /^They get a read-only copy\./;
const names = () => {
  const list = screen.queryByRole("listbox", { name: "People" });
  return list
    ? within(list)
        .getAllByRole("option")
        .map((o) => o.textContent)
    : [];
};

it("offers people before and while you type, says a former name, and asks only once the typing rests", async () => {
  const { field, type, finds } = await show();
  expect(names()).toHaveLength(2);
  fireEvent.change(field, { target: { value: "t" } });
  await type("th");
  expect(finds()).toEqual(["/api/v1/people/find?q=", "/api/v1/people/find?q=th"]);
  expect(names()[0]).toBe("TLThu Lê@thu.le");
  expect(names()[1]).toMatch(/@thu · was @thu\.pham until /);
  expect(screen.getByText(NOTE)).toBeTruthy();
  expect(field.getAttribute("aria-expanded")).toBe("true");
});

it("brings Send and the list into sight when the list opens, and the field after them", async () => {
  const had = HTMLElement.prototype.scrollIntoView;
  const seen: (string | null)[] = [];
  HTMLElement.prototype.scrollIntoView = function (this: HTMLElement) {
    seen.push(this.getAttribute("role") ?? this.getAttribute("type"));
  };
  try {
    const { field } = await show();
    expect(seen).toEqual(["submit", "listbox", "combobox"]);
    fireEvent.keyDown(field, { key: "ArrowDown" });
    expect(seen.at(-1)).toBe("option");
  } finally {
    HTMLElement.prototype.scrollIntoView = had;
  }
});

it("shows one note at a time: the list's own while it is open", async () => {
  const { field } = await show();
  expect([screen.queryByText(NOTE), screen.queryByText(COPY)]).toEqual([expect.anything(), null]);
  fireEvent.keyDown(field, { key: "Escape" });
  expect([screen.queryByText(NOTE), screen.queryByText(COPY)]).toEqual([null, expect.anything()]);
});

it("doesn't claim to know them all when the server offers everybody", async () => {
  await show("everybody");
  expect(names()).toHaveLength(2);
  expect([screen.queryByText(NOTE), screen.queryByText(COPY)]).toEqual([null, expect.anything()]);
});

it("chooses with the arrows and Enter, or a press; Enter with nobody chosen takes what is typed", async () => {
  const { field, type } = await show();
  const added = () =>
    within(screen.getByRole("list", { name: "People added" }))
      .getAllByRole("listitem")
      .map((b) => b.textContent);
  await type("th");
  fireEvent.keyDown(field, { key: "ArrowDown" });
  fireEvent.keyDown(field, { key: "ArrowDown" });
  const second = screen.getAllByRole("option")[1]!;
  expect([second.getAttribute("aria-selected"), field.getAttribute("aria-activedescendant")]).toEqual(["true", second.id]);
  expect(fireEvent.keyDown(field, { key: "Enter" })).toBe(false);
  expect([added(), field.value, names()]).toEqual([["@thu"], "", []]);
  await type("thu.");
  fireEvent.click(screen.getAllByRole("option")[0]!);
  expect(added()).toEqual(["@thu", "@thu.le"]);
  await type("th");
  fireEvent.keyDown(field, { key: "Enter" });
  expect(added()).toEqual(["@thu", "@thu.le", "@th"]);
});

it("leaves a chosen name out of the list and the arrow keys", async () => {
  const { field, type } = await show();
  fireEvent.click(screen.getAllByRole("option")[0]!);
  await type("th");
  expect(names()).toHaveLength(1);
  fireEvent.keyDown(field, { key: "ArrowDown" });
  fireEvent.keyDown(field, { key: "Enter" });
  expect(screen.getByRole("button", { name: "Remove @thu" })).toBeTruthy();
});

it("closes the list when what is typed or pasted becomes a box, also for an answer on its way", async () => {
  const { field, type, rest } = await show();
  await type("mai");
  expect(names()).toHaveLength(2);
  fireEvent.keyDown(field, { key: "Enter" });
  expect([names(), field.value]).toEqual([[], ""]);
  await rest();
  expect(names()).toEqual([]);
  await type("bao");
  expect(names()).toHaveLength(2);
  fireEvent.paste(field, { clipboardData: { getData: () => "a@x.com, b@x.com" } });
  expect([names(), field.value]).toEqual([[], ""]);
  await rest();
  expect(names()).toEqual([]);
});

it("asks for the name put back into the field, not for what was typed before", async () => {
  const { field, type, rest, finds } = await show();
  await type("no name!");
  fireEvent.keyDown(field, { key: "Enter" });
  act(() => field.blur());
  fireEvent.click(screen.getByRole("button", { name: /^Change / }));
  await rest();
  expect(field.value).not.toBe("");
  expect(finds().at(-1)).toBe(`/api/v1/people/find?${new URLSearchParams({ q: field.value })}`);
});

it("closes the list with Escape, not the dialog; the next Escape closes the dialog", async () => {
  const { field, close } = await show();
  fireEvent.keyDown(field, { key: "Escape" });
  expect([names(), close.mock.calls.length]).toEqual([[], 0]);
  fireEvent.keyDown(field, { key: "Escape" });
  expect(close).toHaveBeenCalledTimes(1);
});

it("stays where it is until a press beside it is a click, so that the button pressed doesn't move away", async () => {
  const { field, rest } = await show();
  fireEvent.pointerDown(document.body);
  act(() => field.blur());
  expect(names()).toHaveLength(2);
  fireEvent.pointerUp(document.body);
  await rest();
  expect(names()).toEqual([]);
  act(() => field.focus());
  await rest();
  act(() => field.blur());
  expect(names()).toEqual([]);
});

it("names the server when there are several places, and offers nobody for another source", async () => {
  await show("known", [host()]);
  expect(names()[0]).toBe("TLThu Lê@thu.le on c.test");
  fireEvent.change(screen.getByLabelText("Via"), { target: { value: "h1" } });
  expect(names()).toEqual([]);
});

it("works without a list on a server that has none", async () => {
  const { type, finds } = await show("known", [], () => ({ status: 404, body: { error: { kind: "not_found", message: "no" } } }));
  await type("t");
  expect([names(), finds().length]).toEqual([[], 1]);
});

it("keeps offering who fits while the server takes no more questions, and asks again after its wait", async () => {
  let full = false;
  const { type, finds } = await show("known", [], () =>
    full
      ? { status: 429, body: { error: { kind: "rate_limited", message: "too many attempts", retry_after: 40 } } }
      : { body: { people: [thu, pham] } },
  );
  full = true;
  await type("thu p");
  expect(names()).toEqual([expect.stringContaining("Thu Phạm")]);
  await type("thu");
  expect(names()).toHaveLength(2);
  expect(finds()).toHaveLength(2);
  full = false;
  await act(() => vi.advanceTimersByTimeAsync(40_000));
  expect(finds().slice(2)).toEqual(["/api/v1/people/find?q=thu"]);
  expect(names()).toHaveLength(2);
});

it("forgets whom the arrow keys chose as soon as something else is typed, before the new list is there", async () => {
  const { field } = await show();
  fireEvent.keyDown(field, { key: "ArrowDown" });
  fireEvent.change(field, { target: { value: "@alex" } });
  // Not taken by the list: Enter adds what is typed.
  fireEvent.keyDown(field, { key: "Enter" });
  expect(screen.getByLabelText("People added").textContent).toBe("@alex");
});

it("keeps whom the arrow keys chose when the server's answer has the same people", async () => {
  const { field, rest, finds } = await show();
  fireEvent.change(field, { target: { value: "th" } });
  // Offered at once, from the list before; the answer for "th" is still to come.
  fireEvent.keyDown(field, { key: "ArrowDown" });
  await rest();
  expect(finds()).toHaveLength(2);
  fireEvent.keyDown(field, { key: "Enter" });
  expect(screen.getByLabelText("People added").textContent).toBe("@thu.le");
});

it("shows somebody without a display name by the @name, once", async () => {
  await show("known", [], () => ({ body: { people: [{ id: "o9", handle: "pham.hong.nhung", name: "", known: true }] } }));
  expect(names()[0]?.match(/@pham\.hong\.nhung/g)).toHaveLength(1);
});

it("keeps the one exact match visible until chosen", async () => {
  const { type } = await show("known", [], () => ({ body: { people: [thu] } }));
  await type("@thu.le");
  expect(names()).toEqual(["TLThu Lê@thu.le"]);
  fireEvent.click(screen.getByRole("option"));
  expect(names()).toEqual([]);
});
