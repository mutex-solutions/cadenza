import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { aSource, shellOf } from "../../test/shellSources";
import { fakeClient } from "../../test/source";
import { ManageSheets, type Managed } from "./ManageSheets";
import { screenReaderProblems } from "../../test/a11y";

const HOME = aSource("http://cz.local", "Home");
const ITEM = { id: "u1", title: "Receipts", kind: "upload" } as unknown as LibraryItem;

async function show(action: Managed["action"], answers: Record<string, unknown> = {}) {
  const { client, call } = fakeClient({ "artifact-rename": undefined, "artifact-delete": undefined, ...answers });
  const { shell, sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
  const onClose = jest.fn();
  await render(<ManageSheets target={{ source: HOME.id, item: ITEM, action }} onClose={onClose} />, { wrapper: Wrapper });
  return { call, shell, sources, onClose };
}

describe("ManageSheets", () => {
  it("renames, then closes and reloads the library", async () => {
    const s = await show("rename");
    expect(screen.getByTestId("rename-save").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByTestId("rename-title"), " Receipts 2026 ");
    await fireEvent.press(screen.getByTestId("rename-save"));
    await waitFor(() => expect(s.onClose).toHaveBeenCalled());
    expect(s.call).toHaveBeenCalledWith("artifact-rename", { params: { id: "u1" }, body: { title: "Receipts 2026" } });
    expect(s.shell.toast).toHaveBeenCalledWith("Renamed");
    expect(s.sources.library.reload).toHaveBeenCalledWith(HOME.id);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("asks before deleting, and keeps the sheet with the error when it fails", async () => {
    const s = await show("delete", { "artifact-delete": new Error("nope") });
    expect(screen.getByRole("header", { name: "Delete “Receipts”?" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("artifact-delete", { params: { id: "u1" } }));
    expect(s.onClose).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    expect(s.onClose).toHaveBeenCalled();
  });
});
