import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { showPage } from "../../test/settingsPage";
import { AccessPage } from "./AccessPage";
import { SettingsErrors } from "./settingsErrors";

const show = async (access: unknown, more: Record<string, unknown> = {}) => {
  const s = await showPage(
    <SettingsErrors>
      <AccessPage />
    </SettingsErrors>,
    {
      access,
      "access-level": ({ body }: { body: { level: number } }) => body,
      "access-agents-edit": ({ body }: { body: { agents_edit: string } }) => ({ level: 2, ...body }),
      mutes: { mutes: [] },
      machines: { machines: [] },
      sessions: { sessions: [] },
      ...more,
    },
  );
  return { ...s, toast: jest.mocked(s.shell.toast) };
};
const level = (n: number) => screen.getByTestId(`level-${n}`);

describe("Agent access", () => {
  it("checks the server's level, changes it and restores it from the toast", async () => {
    const { call, toast } = await show({ level: 3 });
    expect(await screen.findAllByRole("radio")).toHaveLength(4);
    expect(level(3)).toBeChecked();
    expect(level(4)).toHaveProp("accessibilityLabel", "Everything. Except “Only you” notes");
    await fireEvent.press(level(1));
    expect(call).toHaveBeenCalledWith("access-level", { body: { level: 1 } });
    expect(level(1)).toBeChecked();
    expect(toast).toHaveBeenCalledWith("Agents read without asking: Own work", expect.any(Function));
    await act(toast.mock.calls[0]?.[1] as () => void);
    expect(call).toHaveBeenCalledWith("access-level", { body: { level: 3 } });
    expect(level(3)).toBeChecked();
    expect(toast).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("chooses whether agents edit each other's work, and restores it from the toast", async () => {
    const { call, toast } = await show({ level: 2, agents_edit: "own" });
    expect(await screen.findAllByRole("radio")).toHaveLength(6);
    expect(screen.getByRole("header", { name: "Edit without asking" })).toBeTruthy();
    expect(screen.getByTestId("edit-own")).toBeChecked();
    await fireEvent.press(screen.getByTestId("edit-each_other"));
    expect(call).toHaveBeenCalledWith("access-agents-edit", { body: { agents_edit: "each_other" } });
    expect(screen.getByTestId("edit-each_other")).toBeChecked();
    await act(toast.mock.calls[0]?.[1] as () => void);
    expect(call).toHaveBeenCalledWith("access-agents-edit", { body: { agents_edit: "own" } });
    expect(screen.getByTestId("edit-own")).toBeChecked();
    expect(toast).toHaveBeenCalledTimes(1);
  });

  it("leaves out what an older server doesn't know", async () => {
    await show({ level: 2 }, { retention: { archived_days: 0 }, grants: new ApiError("not_found", "no such API call", 404) });
    expect(await screen.findAllByRole("radio")).toHaveLength(4);
    expect(screen.queryByText("Edit without asking")).toBeNull();
    expect(screen.queryByTestId("agents-archive")).toBeNull();
    expect(screen.queryByTestId("muted")).toBeNull();
    expect(screen.queryByTestId("row-keys")).toBeNull();
    // Reading them says why once it is pressed; the count is left out.
    expect(screen.getByRole("button", { name: "Permissions" })).toBeTruthy();
    expect(screen.queryByText(/no such API call/i)).toBeNull();
  });

  it("shows the load error instead of offering a guessed level", async () => {
    await show(new PlainError("access unavailable"));
    expect(await screen.findByText("Access unavailable.")).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
  });

  it("goes back to the old level when a new one can't be saved", async () => {
    await show({ level: 3 }, { "access-level": new PlainError("offline") });
    await fireEvent.press(await screen.findByTestId("level-1"));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(level(3)).toBeChecked();
  });

  it("after narrowing, says how many stay readable through your permissions, beside Undo", async () => {
    const g = (id: string, artifact_id: string) => ({
      id,
      artifact_id,
      scope: "machine",
      subject_id: "m1",
      origin: "owner",
      created_at: 1,
    });
    const { toast } = await show({ level: 3 }, { grants: { grants: [g("g1", "a1"), g("g2", "a2"), g("g3", "a2")] } });
    expect(await screen.findByRole("button", { name: "Permissions, 3" })).toBeTruthy();
    await fireEvent.press(level(1));
    await waitFor(() => expect(toast).toHaveBeenCalled());
    expect(toast.mock.calls[0]?.[0]).toMatch(/^Agents read without asking: Own work\. 2 artifacts are still readable/);
  });

  it("lets agents archive each other's work, one save at a time", async () => {
    const saves: ((v: object) => void)[] = [];
    const { call } = await show(
      { level: 2 },
      { retention: { archived_days: 90, agents_archive_others: false }, "retention-set": () => new Promise((r) => saves.push(r)) },
    );
    const row = await screen.findByRole("switch", { name: "Archive each other's work" });
    expect(row).not.toBeChecked();
    await fireEvent.press(row);
    await fireEvent.press(screen.getByTestId("agents-archive"));
    expect(call.mock.calls.filter(([name]) => name === "retention-set")).toEqual([
      ["retention-set", { body: { agents_archive_others: true } }],
    ]);
    await act(async () => saves[0]!({ archived_days: 90, agents_archive_others: true }));
    expect(screen.getByTestId("agents-archive")).toBeChecked();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("turns the switch back when saving fails", async () => {
    await show(
      { level: 2 },
      { retention: { archived_days: 90, agents_archive_others: false }, "retention-set": new PlainError("not saved") },
    );
    await fireEvent.press(await screen.findByTestId("agents-archive"));
    expect(await screen.findByText("Not saved.")).toBeTruthy();
    expect(screen.getByTestId("agents-archive")).not.toBeChecked();
  });

  it("follows a level chosen elsewhere", async () => {
    const access = { level: 2 };
    const { tell } = await show(() => ({ ...access }));
    await screen.findAllByRole("radio");
    access.level = 4;
    await act(async () => tell("home", "access.changed"));
    expect(level(4)).toBeChecked();
  });
});
