import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ShellContext, type Shell } from "../../app/shell";
import { SYNC_OFF } from "@cadenza/app-state";
import { SafeArea } from "../../test/safeArea";
import { SettingsSyncSection } from "./SettingsSyncSection";

function shellWith(on: boolean, call = jest.fn<(...a: unknown[]) => Promise<unknown>>().mockResolvedValue(undefined)) {
  const setChoice = jest.fn();
  const conn = { source: { id: "home", name: "Home", url: "http://192.168.1.5:20123", addedAt: 0 }, signedIn: true, client: { call } };
  const shell = {
    sources: { conns: { home: conn }, list: [conn.source] },
    settingsSync: { choice: { ...SYNC_OFF, on, through: "" }, last: 0, setChoice, syncNow: jest.fn() },
  } as unknown as Shell;
  return { shell, setChoice, call };
}

describe("SettingsSyncSection", () => {
  it("turns sync on through the signed-in source", async () => {
    const { shell, setChoice } = shellWith(false);
    await render(
      <ShellContext.Provider value={shell}>
        <SafeArea>
          <SettingsSyncSection />
        </SafeArea>
      </ShellContext.Provider>,
    );
    await fireEvent(screen.getByTestId("settings-sync"), "onChange", true);
    expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ on: true, through: "http://192.168.1.5:20123" }));
  });

  it("stops everywhere by deleting what was synced", async () => {
    const { shell, setChoice, call } = shellWith(true);
    await render(
      <ShellContext.Provider value={shell}>
        <SafeArea>
          <SettingsSyncSection />
        </SafeArea>
      </ShellContext.Provider>,
    );
    await fireEvent.press(screen.getByTestId("sync-stop-everywhere"));
    expect(call).not.toHaveBeenCalledWith("synced-settings-clear");
    await fireEvent.press(screen.getByText("Stop and delete"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("synced-settings-clear"));
    expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ on: false }));
  });
});
