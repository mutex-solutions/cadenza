import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ApiError, PlainError } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import type { Shell } from "../../app/shell";
import { aSource, shellOf } from "../../test/shellSources";
import { fakeClient } from "../../test/source";
import { ManageSheets, type Managed } from "./ManageSheets";
import { screenReaderProblems } from "../../test/a11y";

const HOME = aSource("http://cz.local", "Home");
const ITEM = { id: "u1", title: "Receipts", kind: "upload" } as unknown as LibraryItem;

async function show(action: Managed["action"], answers: Record<string, unknown> = {}) {
  const { client, call } = fakeClient({
    "artifact-rename": undefined,
    "artifact-delete": undefined,
    "shared-report": undefined,
    ...answers,
  });
  const { shell, sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
  const onClose = jest.fn();
  await render(<ManageSheets target={{ source: HOME.id, item: ITEM, action }} onClose={onClose} />, { wrapper: Wrapper });
  return { call, shell, sources, onClose };
}

/** What Undo does on the last message. */
const undoOf = (toast: unknown) => jest.mocked(toast as Shell["toast"]).mock.lastCall?.[1] as () => void;

describe("ManageSheets", () => {
  it("renames, then closes and reloads the library", async () => {
    const s = await show("rename");
    expect(screen.getByTestId("rename-save").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByTestId("rename-title"), " Receipts 2026 ");
    await fireEvent.press(screen.getByTestId("rename-save"));
    await waitFor(() => expect(s.onClose).toHaveBeenCalled());
    expect(s.call).toHaveBeenCalledWith("artifact-rename", { params: { id: "u1" }, body: { title: "Receipts 2026" } });
    expect(s.shell.toast).toHaveBeenCalledWith("Renamed", expect.any(Function));
    expect(s.sources.library.reload).toHaveBeenCalledWith(HOME.id);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("Undo puts the old name back and reloads the library", async () => {
    const s = await show("rename");
    await fireEvent.changeText(screen.getByTestId("rename-title"), "Receipts 2026");
    await fireEvent.press(screen.getByTestId("rename-save"));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalled());
    s.sources.library.reload.mockClear();
    undoOf(s.shell.toast)();
    await waitFor(() => expect(s.sources.library.reload).toHaveBeenCalledWith(HOME.id));
    expect(s.call).toHaveBeenLastCalledWith("artifact-rename", { params: { id: "u1" }, body: { title: "Receipts" } });
  });

  it("says why Undo failed", async () => {
    const answers = [() => undefined, () => Promise.reject(new PlainError("Offline"))];
    const s = await show("rename", { "artifact-rename": () => answers.shift()?.() });
    await fireEvent.changeText(screen.getByTestId("rename-title"), "Receipts 2026");
    await fireEvent.press(screen.getByTestId("rename-save"));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalled());
    undoOf(s.shell.toast)();
    await waitFor(() => expect(s.shell.toast).toHaveBeenLastCalledWith("Offline."));
  });

  it("reports a copy with the reason", async () => {
    const s = await show("report");
    await fireEvent.changeText(screen.getByTestId("report-why"), " rude ");
    await fireEvent.press(screen.getByTestId("report-send"));
    await waitFor(() => expect(s.onClose).toHaveBeenCalled());
    expect(s.call).toHaveBeenCalledWith("shared-report", { params: { id: "u1" }, body: { reason: "rude" } });
    expect(s.shell.toast).toHaveBeenCalledWith("Report sent to admins");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("asks before deleting, and keeps the sheet with the error when it fails", async () => {
    const s = await show("delete", { "artifact-delete": new PlainError("nope") });
    expect(screen.getByRole("header", { name: "Delete “Receipts”?" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("artifact-delete", { params: { id: "u1" } }));
    expect(s.onClose).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    expect(s.onClose).toHaveBeenCalled();
  });

  it("deletes with Undo and leaves the copies alone", async () => {
    const s = await show("delete", {
      version: { features: ["delete-with-copies"] },
      "artifact-delete": { restore_days: 7 },
      "artifact-restore": undefined,
    });
    expect(screen.getByRole("switch", { name: /^Also remove the copies/ }).props.accessibilityState.checked).toBe(false);
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(s.onClose).toHaveBeenCalled());
    expect(s.call.mock.calls.map((c) => c[0])).toEqual(["version", "artifact-delete"]);
    expect(s.shell.toast).toHaveBeenCalledWith("Deleted “Receipts”. Copies elsewhere stay.", expect.any(Function));
    expect(s.sources.library.removed).toHaveBeenCalledWith(HOME.id, "u1");
    // The store reloads by itself: once is enough.
    expect(s.sources.library.reload).not.toHaveBeenCalled();
    expect(s.sources.library.returned).not.toHaveBeenCalled();
    undoOf(s.shell.toast)();
    await waitFor(() => expect(s.sources.library.returned).toHaveBeenCalledWith(HOME.id, "u1"));
    expect(s.call).toHaveBeenLastCalledWith("artifact-restore", { params: { id: "u1" } });
    expect(s.shell.toast).toHaveBeenLastCalledWith("“Receipts” is back");
  });

  it("removes the copies too when switched on", async () => {
    const s = await show("delete", {
      version: { features: ["delete-with-copies"] },
      "artifact-delete-copies": { restore_days: 7, copies_removed: 1 },
    });
    const copies = () => screen.getByRole("switch", { name: /^Also remove the copies/ });
    await waitFor(() => expect(copies().props.accessibilityState.disabled).toBe(false));
    await fireEvent.press(copies());
    await fireEvent.press(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(s.onClose).toHaveBeenCalled());
    expect(s.call.mock.calls.map((c) => c[0])).toEqual(["version", "artifact-delete-copies"]);
    expect(s.shell.toast).toHaveBeenCalledWith("Deleted “Receipts” and its copies", expect.any(Function));
  });

  it("shows partial removal and reloads the library while the sheet stays open", async () => {
    const s = await show("delete", {
      version: { features: ["delete-with-copies"] },
      "artifact-delete-copies": new ApiError(
        "unavailable",
        "Could not reach “Team site”. The artifact was not deleted. Already removed: the public page on “Studio”.",
        503,
        "try again when “Team site” answers",
      ),
    });
    const copies = () => screen.getByRole("switch", { name: /^Also remove the copies/ });
    await waitFor(() => expect(copies().props.accessibilityState.disabled).toBe(false));
    await fireEvent.press(copies());
    await fireEvent.press(screen.getByRole("button", { name: "Delete" }));
    expect(await screen.findByText(/already removed: the public page on “Studio”\. Try again when “Team site” answers\./i)).toBeTruthy();
    expect(s.onClose).not.toHaveBeenCalled();
    expect(copies().props.accessibilityState.checked).toBe(true);
    expect(s.sources.library.reload).toHaveBeenCalledWith(HOME.id);
  });

  it("offers no removing of copies on a server that can't, and says where to", async () => {
    await show("delete", { version: { server: "0.3.1" } });
    await waitFor(() => expect(screen.queryByRole("switch")).toBeNull());
    expect(screen.getByText(/stay too, unless you remove them in Settings → Sharing\./)).toBeTruthy();
  });

  it("warns of people and share links when there are any", async () => {
    await show("delete", {
      version: { features: ["share", "delete-with-copies"] },
      sharing: {
        role: "owner",
        owner: { id: "o_mai", name: "Mai", server: "s" },
        people: [{ state: "in" }],
        links: [{ id: "l1", state: "open", role: "view", created_at: 0 }],
      },
    });
    await waitFor(() =>
      expect(screen.getByText(/People lose access and share links stop working\. Undo won't bring those back\./)).toBeTruthy(),
    );
  });
});
