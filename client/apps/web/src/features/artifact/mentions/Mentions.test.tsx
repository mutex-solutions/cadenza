/** An interrupted check of an older source must not strand the owner's questions. */
import { act, fireEvent, screen, within } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { heardFeatures } from "@cadenza/app-state";
import { ToastView } from "@cadenza/ui-web";
import styles from "./mentions.css?inline";
import Mentions from "./Mentions.tsx";

it.each([503, 404])("checks again on resync after a temporary failure, not a missing endpoint (%s)", async (status) => {
  let tries = 0;
  let settled = false;
  const person = { id: "o_mai", handle: "mai", name: "Mai Tran", server: "example.test" };
  const { services } = makeServices({
    "GET /api/v1/settings/mentions": () =>
      ++tries === 1
        ? { status, body: { error: { kind: status === 404 ? "not_found" : "unavailable", message: "unavailable" } } }
        : { body: { level: "view" } },
    "GET /api/v1/artifacts/t1/sharing": () => ({ body: { role: "owner", people: [] } }),
    "GET /api/v1/artifacts/t1/mentions": () => ({
      body: { items: settled ? [] : [{ person, by_kind: "agent", remember: true, excerpt: "Ask @mai" }] },
    }),
  });
  const listeners = new Set<Parameters<typeof services.onChange>[0]>();
  services.onChange = (fn) => {
    listeners.add(fn);
    return () => listeners.delete(fn);
  };
  await act(async () => {
    renderWith(
      <Mentions
        id="t1"
        hasRoster={false}
        column={{ current: document.createElement("div") }}
        names={{ sessions: [], machines: [] }}
        refresh={() => {}}
      />,
      services,
    );
  });
  expect(tries).toBe(1);
  await act(async () => {
    for (const fn of [...listeners]) fn();
  });
  if (status === 503) expect(screen.getByText(/later mentions/)).toBeTruthy();
  expect(tries).toBe(status === 503 ? 2 : 1);
  expect(!!screen.queryByRole("region", { name: /wants to share this with @mai/ })).toBe(status === 503);
  if (status === 503) {
    settled = true;
    await act(async () => {
      for (const fn of [...listeners]) fn({ seq: 1, kind: "sharing.changed", thread: "t2", ref: "mention-shared:o_mai", at: 1 });
    });
    expect(screen.queryByText(/later mentions/)).toBeNull();
  }
});

it("waits for the pending membership read on a sharing server", async () => {
  let probes = 0;
  const { services } = makeServices({
    "GET /api/v1/settings/mentions": () => {
      probes++;
      return { body: { level: "view" } };
    },
  });
  heardFeatures(services.client, ["share"]);
  await act(async () => {
    const column = { current: document.createElement("div") };
    const names = { sessions: [], machines: [] };
    renderWith(<Mentions id="t1" hasRoster={false} column={column} names={names} refresh={() => {}} />, services);
  });
  expect(probes).toBe(0);
});

const mai = { id: "o_mai", handle: "mai", name: "Mai Tran", server: "example.test" };
const lan = { id: "o_lan", handle: "lan", name: "Lan", server: "example.test" };
type Asked = Record<string, unknown>;

/** The owner's artifact with the questions `answer` gives, read again by `hear`. */
async function owned(answer: () => { status?: number; body?: unknown }) {
  const { services } = makeServices({ "GET /api/v1/artifacts/t1/mentions": answer });
  const listeners = new Set<Parameters<typeof services.onChange>[0]>();
  services.onChange = (fn) => {
    listeners.add(fn);
    return () => listeners.delete(fn);
  };
  const column = { current: document.createElement("div") };
  const names = { sessions: [], machines: [] };
  await act(async () => {
    renderWith(
      <>
        <Mentions id="t1" hasRoster roster={{ people: [], links: [] }} column={column} names={names} refresh={() => {}} />
        <ToastView toaster={services.toaster} />
      </>,
      services,
    );
  });
  const hear = () =>
    act(async () => {
      for (const fn of [...listeners]) fn();
    });
  return { services, hear };
}
const asked = (person: Asked, more: Asked = {}) => ({ person, by_kind: "agent", by_id: "s", place: "p", excerpt: "Ask", ...more });

it("says when the questions could not be read, and reads them again", async () => {
  let status = 503;
  const { hear } = await owned(() => (status === 200 ? { body: { items: [asked(mai)] } } : { status }));
  expect(screen.getByText(/Couldn't load mentions/)).toBeTruthy();
  status = 200;
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  const card = await screen.findByRole("region", { name: /@mai/ });
  expect(screen.queryByText(/Couldn't load mentions/)).toBeNull();
  status = 503;
  await hear();
  expect(card.isConnected).toBe(true);
});

it("stays quiet on a server without mentions", async () => {
  await owned(() => ({ status: 404, body: { error: { kind: "not_found", message: "not found" } } }));
  expect(screen.queryByText(/Couldn't load mentions/)).toBeNull();
});

it.each([
  ["edit", "Allow also covers later mentions of this person, then with Can edit. Undo it in Settings → People."],
  ["view", "Allow also covers later mentions of this person. Undo it in Settings → People."],
])("says what later mentions give: %s", async (level, words) => {
  await owned(() => ({ body: { items: [asked(mai, { remember: true, level })] } }));
  expect(screen.getByText(words)).toBeTruthy();
});

it("leads to a new question about your own words that is out of sight", async () => {
  let items: Asked[] = [];
  const { hear, services } = await owned(() => ({ body: { items } }));
  const rect = vi.spyOn(HTMLElement.prototype, "getBoundingClientRect");
  const scroll = vi.fn();
  Element.prototype.scrollIntoView = scroll;
  try {
    rect.mockReturnValue(new DOMRect(0, 100, 300, 200));
    items = [asked(mai, { by_kind: "owner" })];
    await hear();
    expect(services.toaster.getState()).toBeNull();
    rect.mockReturnValue(new DOMRect(0, -1900, 300, 200));
    items = [...items, asked(lan, { by_kind: "owner" })];
    act(() => services.toaster.show("Comment added", () => undefined));
    await hear();
    // Undo keeps its time; then the notice comes.
    expect(screen.getByRole("button", { name: "Undo" })).toBeTruthy();
    act(() => services.toaster.dismiss());
    expect(screen.getByText("@lan wasn’t invited")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show" }));
    expect(scroll).toHaveBeenCalled();
    expect(document.activeElement).toBe(screen.getByRole("region", { name: /@lan/ }));
  } finally {
    rect.mockRestore();
  }
});

it("keeps cards and the small lines in them apart", async () => {
  const sheet = document.createElement("style");
  sheet.textContent = styles;
  document.head.append(sheet);
  try {
    await owned(() => ({ body: { items: [asked(mai, { remember: true }), asked(lan)] } }));
    const [first, second] = screen.getAllByRole("region");
    expect(getComputedStyle(second!).marginTop).toBe("8px");
    expect(getComputedStyle(within(first!).getByText(/later mentions/)).marginTop).toBe("6px");
  } finally {
    sheet.remove();
  }
});
