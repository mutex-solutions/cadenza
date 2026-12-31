// What is dropped is never lost: before the app listens, while the dialog loads, and while it is open.
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import start from "../../../../public/start.js?raw";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { stopEarlyDrops } from "./earlyFiles.ts";
import { UploadHost } from "./UploadHost.tsx";
import { useFileDrop } from "./useFileDrop.ts";

/** Set by a test to hold the dialog's file back. */
let comes: Promise<void> | undefined;
vi.mock("./UploadDialog.tsx", async (real) => {
  await comes;
  return real();
});

/** Drops a file, or drags it over the page; true when the page took it, false when the browser would open it. */
function drop(name: string, kind = "drop"): boolean {
  const e = new Event(kind, { bubbles: true, cancelable: true });
  Object.assign(e, { dataTransfer: { types: ["Files"], files: [new File(["x"], name)] } });
  act(() => void document.body.dispatchEvent(e));
  return e.defaultPrevented;
}
const services = () => makeServices({ "GET /api/v1/machines": () => ({ body: { machines: [] } }) }).services;
const sheet = () => screen.findByRole("dialog", { name: "Upload 1 file" });
const close = async () => fireEvent.click(within(await sheet()).getByRole("button", { name: "Close" }));

beforeEach(() => {
  vi.stubGlobal("fetch", () => new Promise(() => undefined));
  new Function(start)();
});
afterEach(() => {
  cleanup();
  stopEarlyDrops();
  vi.unstubAllGlobals();
});

it("says that it waits for the dialog, which opens with a file dropped before the app was there, and once", async () => {
  const { resolve, promise } = Promise.withResolvers<void>();
  comes = promise;
  expect(drop("notes.txt")).toBe(true);
  renderWith(<UploadHost />, services());
  expect(screen.getByRole("status").textContent).toBe("Getting ready to upload 1 file…");
  resolve();
  expect((await sheet()).textContent).toContain("notes.txt");
  expect(screen.queryByRole("status")).toBeNull();
  await close();
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("keeps files dropped while the dialog is open for one of their own", async () => {
  renderWith(<UploadHost />, services());
  expect(drop("first.txt")).toBe(true);
  expect((await sheet()).textContent).toContain("first.txt");
  expect(drop("second.txt")).toBe(true);
  expect((await sheet()).textContent).not.toContain("second.txt");
  await close();
  await waitFor(async () => expect((await sheet()).textContent).toContain("second.txt"));
  expect((within(await sheet()).getByRole("textbox", { name: "Name" }) as HTMLInputElement).value).toBe("second.txt");
  await close();
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("says that a folder can't be added, and offers the files dropped with it", async () => {
  const all = services();
  const show = vi.spyOn(all.toaster, "show");
  const words = "Folders can't be added. Choose the files inside.";
  renderWith(<UploadHost />, all);
  const folder = new File(["x"], "holiday");
  const file = new File(["x"], "notes.txt");
  const item = (f: File, isDirectory: boolean) => ({ kind: "file", webkitGetAsEntry: () => ({ isDirectory }), getAsFile: () => f });
  const dropAll = (files: File[], items: object[]) => {
    const e = new Event("drop", { bubbles: true, cancelable: true });
    Object.assign(e, { dataTransfer: { types: ["Files"], files, items } });
    act(() => void document.body.dispatchEvent(e));
    expect(e.defaultPrevented).toBe(true);
  };
  dropAll([folder], [item(folder, true)]);
  expect(show.mock.calls).toEqual([[words]]);
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.queryByRole("status")).toBeNull();
  dropAll([folder, file], [{ kind: "string" }, item(folder, true), item(file, false)]);
  expect(show.mock.calls).toEqual([[words], [words]]);
  const text = (await sheet()).textContent;
  expect(text).toContain("notes.txt");
  expect(text).not.toContain("holiday");
  await close();
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("says it too of a folder dropped before the app was there, and once", async () => {
  const e = new Event("drop", { bubbles: true, cancelable: true });
  const files = [new File(["x"], "holiday"), new File(["x"], "notes.txt")];
  const items = files.map((f) => ({ kind: "file", webkitGetAsEntry: () => ({ isDirectory: f.name === "holiday" }) }));
  Object.assign(e, { dataTransfer: { types: ["Files"], files, items: [{ kind: "string" }, ...items] } });
  document.body.dispatchEvent(e);
  expect(e.defaultPrevented).toBe(true);
  const all = services();
  const show = vi.spyOn(all.toaster, "show");
  const { unmount } = renderWith(<UploadHost />, all);
  expect((await sheet()).textContent).toContain("notes.txt");
  expect(screen.getByRole("dialog").textContent).not.toContain("holiday");
  unmount();
  renderWith(<UploadHost />, all);
  expect(show.mock.calls).toEqual([["Folders can't be added. Choose the files inside."]]);
});

it("leaves what is pasted into the open dialog to its Name field", async () => {
  renderWith(<UploadHost />, services());
  expect(drop("first.txt")).toBe(true);
  const name = within(await sheet()).getByRole("textbox", { name: "Name" });
  // As a cell copied from a spreadsheet: its text, and a picture of it as a file.
  const paste = new Event("paste", { bubbles: true, cancelable: true });
  Object.assign(paste, { clipboardData: { files: [new File(["x"], "image.png")] } });
  act(() => void name.dispatchEvent(paste));
  expect(paste.defaultPrevented).toBe(false);
  await close();
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("takes nothing itself once the page's own listeners are to take what is dropped", () => {
  stopEarlyDrops();
  expect(drop("notes.txt")).toBe(false);
});

it("lets a file be dragged over the page for as long as it would keep it", () => {
  expect(drop("notes.txt", "dragover")).toBe(true);
  stopEarlyDrops();
  expect(drop("notes.txt", "dragover")).toBe(false);
});

// During an update a page can get this start.js with the app of the version before, which never calls stop.
it("leaves files to an app that listens without taking over, and keeps none of them", () => {
  const taken: string[] = [];
  function Before() {
    useFileDrop((files) => taken.push(...files.map((f) => f.name)));
    return null;
  }
  expect(drop("early.txt")).toBe(true);
  renderWith(<Before />, services());
  expect(drop("first.txt")).toBe(true);
  expect(drop("second.txt")).toBe(true);
  expect(taken).toEqual(["first.txt", "second.txt"]);
  expect(window.cadenzaDropped?.files.flat().map((f) => f.name)).toEqual(["early.txt"]);
});
