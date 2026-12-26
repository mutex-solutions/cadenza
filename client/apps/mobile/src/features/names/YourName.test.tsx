import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient, renderInApp } from "../../test/artifact";
import { YourName } from "./YourName";

const LIVE = { handle: "long.dinh", name: "Long Dinh", people_field: "known" } as PeopleSettings;
const KEPT = { ...LIVE, handle: "", suggested: "long.dinh", suggested_from: "email" };
const DAY = 24 * 60 * 60 * 1000;

async function show(people: PeopleSettings, save: (handle: string) => unknown = (handle) => ({ ...LIVE, handle })) {
  const client = fakeClient({ "people-set": (o) => save((o as { body: { handle: string } }).body.handle) });
  const onSaved = jest.fn();
  const onTakeBack = jest.fn();
  await renderInApp(<YourName people={people} onSaved={onSaved} onTakeBack={onTakeBack} />, { client });
  return { client, onSaved, onTakeBack };
}

const change = () => fireEvent.press(screen.getByTestId("your-name-change"));

describe("YourName", () => {
  it("says what a change does before it happens, and Cancel changes nothing", async () => {
    const s = await show(LIVE);
    expect(screen.getByText("@long.dinh on cadenza.test")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Change your @name" }));
    const d = S.names.dialog;
    for (const words of [d.atOnce, d.old("long.dinh"), d.again]) expect(screen.getByText(words)).toBeTruthy();
    expect(screen.getByTestId("change-name-save")).toBeDisabled();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.changeText(screen.getByLabelText("New @name"), "long");
    await fireEvent.press(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByTestId("change-name-sheet")).toBeNull();
    expect(s.client.call).not.toHaveBeenCalled();
  });

  it("changes the name", async () => {
    const s = await show(LIVE);
    await change();
    await fireEvent.changeText(screen.getByLabelText("New @name"), "long");
    await fireEvent.press(screen.getByRole("button", { name: "Change name" }));
    await waitFor(() => expect(s.onSaved).toHaveBeenCalledWith({ ...LIVE, handle: "long" }));
    expect(s.client.call).toHaveBeenCalledWith("people-set", { body: { handle: "long" } });
    expect(screen.queryByTestId("change-name-sheet")).toBeNull();
  });

  it("keeps the sheet open, and says so, when another name was chosen elsewhere meanwhile", async () => {
    const s = await show(KEPT, () => ({ ...LIVE, handle: "long.47" }));
    await change();
    await fireEvent.press(screen.getByTestId("change-name-save"));
    expect(await screen.findByText("You are @long.47 here now. You chose it in another tab or app.")).toBeTruthy();
    expect(s.onSaved).toHaveBeenCalledWith({ ...LIVE, handle: "long.47" });
    expect(screen.getByTestId("change-name-sheet")).toBeTruthy();
  });

  it("keeps the sheet and says why when a name is not free, or nothing could be saved", async () => {
    let error = new ApiError("conflict", "x", 409, undefined, undefined, { reason: "handle_not_free", free: ["mai.47"] });
    const s = await show(LIVE, () => {
      throw error;
    });
    await change();
    await fireEvent.changeText(screen.getByLabelText("New @name"), "mai");
    await fireEvent.press(screen.getByTestId("change-name-save"));
    expect(await screen.findByText("@mai is not free here.")).toBeTruthy();
    error = new ApiError("offline", "Can't reach the Cadenza server", 0);
    await fireEvent.press(screen.getByRole("button", { name: "@mai.47" }));
    await fireEvent.press(screen.getByTestId("change-name-save"));
    expect(await screen.findByText("Can't reach the Cadenza server.")).toBeTruthy();
    expect(s.onSaved).not.toHaveBeenCalled();
  });

  it("shows a kept name as one nobody sees, and choosing it says nothing of an old one", async () => {
    const s = await show(KEPT);
    expect(screen.getByText(S.names.kept("long.dinh"))).toBeTruthy();
    await change();
    expect(screen.getByText(S.names.dialog.first)).toBeTruthy();
    expect(screen.queryByText(/90 days/)).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Save name" }));
    await waitFor(() => expect(s.onSaved).toHaveBeenCalled());
  });

  it("says that an admin took a name away", async () => {
    await show({ ...KEPT, suggested: "reader.4821", suggested_from: "nothing", handle_taken: "bad.word" });
    expect(screen.getByText("An admin took @bad.word away. You are @reader.4821 now.")).toBeTruthy();
  });

  it("offers no button that can only fail while a change has to wait", async () => {
    const now = Date.now();
    const old = [{ handle: "long.dinh", until: now + 87 * DAY }];
    await show({ ...LIVE, handle: "long", handle_change_at: now + 27 * DAY, old_handles: old });
    expect(screen.getByText(/^Kept for you until .*\. Nobody else can take it\.$/)).toBeTruthy();
    expect(screen.getByText(/^You can change your @name again on /)).toBeTruthy();
    expect(screen.queryAllByRole("button")).toEqual([]);
  });

  it("takes an old name back once a change is possible", async () => {
    const s = await show({ ...LIVE, handle: "long", old_handles: [{ handle: "long.dinh", until: Date.now() + 40 * DAY }] });
    await fireEvent.press(screen.getByRole("button", { name: "Take it back: @long.dinh" }));
    expect(s.onTakeBack).toHaveBeenCalledWith("long.dinh");
  });

  it("gives a server from before @names the field in its old words", async () => {
    const s = await show({ handle: "", name: "Long" } as PeopleSettings);
    expect(screen.getByText("Your handle")).toBeTruthy();
    expect(screen.getByText(S.people.handleHint(""))).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Change your handle" }));
    expect(screen.queryByText(/90 days|@name/)).toBeNull();
    await fireEvent.changeText(screen.getByLabelText("Your handle"), "long");
    await fireEvent.press(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(s.onSaved).toHaveBeenCalled());
  });
});
