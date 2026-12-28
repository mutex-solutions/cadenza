import { describe, expect, it } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { showPage } from "../../test/settingsPage";
import { useMutedRequests } from "./useMutedRequests";

const Row = () => useMutedRequests();
const MACHINE = { id: "m1", name: "vm0", created_at: 1, last_seen_at: 1, sessions: 1 };

function show(fail = false, muted = true) {
  let mutes = muted ? [{ id: "mu1", scope: "machine", subject_id: "m1", created_at: 1 }] : [];
  return showPage(<Row />, {
    mutes: () => ({ mutes }),
    machines: { machines: [MACHINE] },
    sessions: { sessions: [] },
    "mute-remove": () => {
      if (fail) throw new PlainError("Offline");
      mutes = [];
    },
  });
}

describe("Muted requests", () => {
  it("counts them on the row, lists a muted machine and unmutes it", async () => {
    const { call, shell } = await show();
    await fireEvent.press(await screen.findByRole("button", { name: "Muted requests, 1" }));
    expect(screen.getByText("vm0")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Unmute vm0" }));
    await waitFor(() => expect(call).toHaveBeenCalledWith("mute-remove", { params: { id: "mu1" } }));
    expect(shell.toast).toHaveBeenCalledWith("vm0 can ask again");
    await waitFor(() => expect(screen.queryByTestId("muted")).toBeNull());
  });

  it("says why when unmuting fails and keeps the row", async () => {
    await show(true);
    await fireEvent.press(await screen.findByTestId("muted"));
    await fireEvent.press(screen.getByRole("button", { name: "Unmute vm0" }));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(screen.getByText("vm0")).toBeTruthy();
  });

  it("isn't there when nothing is muted", async () => {
    const { call } = await show(false, false);
    await waitFor(() => expect(call).toHaveBeenCalledWith("mutes"));
    expect(screen.queryByTestId("muted")).toBeNull();
  });
});
