import { describe, expect, it } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { MutedRequestsSection } from "./MutedRequestsSection";

const MACHINE = { id: "m1", name: "vm0", created_at: 1, last_seen_at: 1, sessions: 1 };

function setup(fail = false) {
  let mutes = [{ id: "mu1", scope: "machine", subject_id: "m1", created_at: 1 }];
  const client = fakeClient({
    mutes: () => ({ mutes }),
    machines: () => ({ machines: [MACHINE] }),
    sessions: () => ({ sessions: [] }),
    "mute-remove": () => {
      if (fail) throw new PlainError("Offline");
      mutes = [];
      return {};
    },
  });
  const shell = fakeShell();
  return { client, shell, call: client.call, ui: <MutedRequestsSection title="Muted requests" /> };
}

describe("MutedRequestsSection", () => {
  it("lists a muted machine and unmutes it", async () => {
    const s = setup();
    await renderInApp(s.ui, s);
    expect(await screen.findByRole("header", { name: "Muted requests" })).toBeTruthy();
    expect(screen.getByText("vm0")).toBeTruthy();
    expect(screen.getByText("Muted: can't ask you for anything")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Unmute vm0" }));
    await waitFor(() => expect(s.call).toHaveBeenCalledWith("mute-remove", { params: { id: "mu1" } }));
    expect(s.shell.toast).toHaveBeenCalledWith("vm0 can ask again");
    await waitFor(() => expect(screen.queryByRole("header", { name: "Muted requests" })).toBeNull());
  });
  it("says why when unmuting fails and keeps the row", async () => {
    const s = setup(true);
    await renderInApp(s.ui, s);
    await fireEvent.press(await screen.findByRole("button", { name: "Unmute vm0" }));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(screen.getByText("vm0")).toBeTruthy();
  });
  it("renders nothing when nothing is muted", async () => {
    const client = fakeClient({
      mutes: () => ({ mutes: [] }),
      machines: () => ({ machines: [] }),
      sessions: () => ({ sessions: [] }),
    });
    await renderInApp(<MutedRequestsSection title="Muted requests" />, { client });
    expect(screen.queryByRole("header", { name: "Muted requests" })).toBeNull();
  });
});
