import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ShellContext, type Shell } from "../../app/shell";
import { SYNC_OFF } from "@cadenza/app-state";
import { SafeArea } from "../../test/safeArea";
import { SettingsSyncSection } from "./SettingsSyncSection";
import { screenReaderProblems } from "../../test/a11y";

const HOME = "http://192.168.1.5:20123";
const HOSTED = "https://cadenza.mutex.solutions";

function shellWith(on: boolean, opts: { asks?: boolean; hosted?: boolean; homeSignedOut?: boolean; unanswered?: boolean } = {}) {
  const call = jest.fn<(...a: unknown[]) => Promise<unknown>>().mockResolvedValue(undefined);
  const hostedCall = jest.fn<(...a: unknown[]) => Promise<unknown>>().mockResolvedValue(undefined);
  const setChoice = jest.fn();
  const turnOn = jest.fn(async (_through: string, _categories: string[]) => opts.asks === true);
  const join = jest.fn(async (_mode: string) => undefined);
  const home = { source: { id: "home", name: "Home", url: HOME, addedAt: 0 }, signedIn: !opts.homeSignedOut, client: { call } };
  const hosted = {
    source: { id: "hosted", name: "Cadenza Hosted", url: HOSTED, addedAt: 0 },
    signedIn: true,
    client: { call: hostedCall },
  };
  const conns = opts.hosted ? { home, hosted } : { home };
  const shell = {
    sources: { conns, list: Object.values(conns).map((c) => c.source) },
    settingsSync: {
      choice: { ...SYNC_OFF, on, through: on ? HOME : "", joined: on && !opts.unanswered },
      last: 0,
      setChoice,
      syncNow: jest.fn(),
      turnOn,
      join,
    },
  } as unknown as Shell;
  return { shell, setChoice, call, hostedCall, turnOn, join };
}

const show = (shell: Shell) =>
  render(
    <ShellContext.Provider value={shell}>
      <SafeArea>
        <SettingsSyncSection />
      </SafeArea>
    </ShellContext.Provider>,
  );

describe("SettingsSyncSection", () => {
  it("turns sync on through the signed-in source with every category", async () => {
    const { shell, turnOn } = shellWith(false);
    await show(shell);
    await fireEvent(screen.getByTestId("settings-sync"), "onChange", true);
    expect(turnOn).toHaveBeenCalledWith(HOME, ["appearance", "notifications", "sources", "notes"]);
    expect(screen.queryByText("Which settings should this phone use?")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("asks whose settings to use the first time, and joins with the answer", async () => {
    const { shell, join } = shellWith(false, { asks: true });
    await show(shell);
    await fireEvent(screen.getByTestId("settings-sync"), "onChange", true);
    expect(await screen.findByText("Which settings should this phone use?")).toBeTruthy();
    expect(screen.getByText(/Sources are always combined/)).toBeTruthy();
    await fireEvent.press(screen.getByText("Use synced settings"));
    await waitFor(() => expect(join).toHaveBeenCalledWith("theirs"));
  });

  it("asks whose settings to use for sync chosen while adding the source", async () => {
    const { shell, turnOn, join } = shellWith(true, { asks: true, unanswered: true });
    await show(shell);
    expect(await screen.findByText("Which settings should this phone use?")).toBeTruthy();
    expect(turnOn).toHaveBeenCalledTimes(1);
    expect(turnOn).toHaveBeenCalledWith(HOME, ["appearance", "notifications", "sources", "notes"]);
    await fireEvent.press(screen.getByText("Use this device's settings"));
    await waitFor(() => expect(join).toHaveBeenCalledWith("mine"));
  });

  it("waits for the sign-in before asking, when the source chosen is signed out", async () => {
    const { shell, turnOn } = shellWith(true, { asks: true, unanswered: true, homeSignedOut: true });
    await show(shell);
    expect(screen.getByText(/Sync paused: sign in to Home again/)).toBeTruthy();
    expect(turnOn).not.toHaveBeenCalled();
  });

  it("names the source it syncs through, lists what syncs, and can switch to Cadenza Hosted", async () => {
    const { shell, setChoice, turnOn } = shellWith(true, { hosted: true });
    await show(shell);
    expect(screen.getByText(/Syncs through Home/)).toBeTruthy();
    expect(screen.getByText("Appearance")).toBeTruthy();
    // It only copies the choices: a switch called "Notifications" was taken for the real one.
    expect(screen.queryByText("Notifications")).toBeNull();
    expect(screen.getByText("Notification choices")).toBeTruthy();
    expect(screen.getByText(/It doesn't turn notifications on/)).toBeTruthy();
    expect(screen.getByText("List of sources")).toBeTruthy();
    expect(screen.getByText(/Who can read a new note\. Needs a server on 0\.3\.7 or newer\./)).toBeTruthy();
    await fireEvent(screen.getByTestId("sync-notifications"), "onChange", false);
    expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ categories: ["appearance", "sources", "notes"] }));
    await fireEvent.press(screen.getByText("Cadenza Hosted"));
    await waitFor(() => expect(turnOn).toHaveBeenCalledWith(HOSTED, ["appearance", "notifications", "sources", "notes"]));
  });

  it("with two sources, asks which one and what syncs before sending anything", async () => {
    const { shell, turnOn } = shellWith(false, { hosted: true });
    await show(shell);
    await fireEvent(screen.getByTestId("settings-sync"), "onChange", true);
    expect(turnOn).not.toHaveBeenCalled();
    expect(await screen.findByText("Turn on settings sync")).toBeTruthy();
    expect(screen.getByTestId("sync-choose-on")).toBeDisabled();
    await fireEvent.press(screen.getByRole("radio", { name: "Home" }));
    await fireEvent(screen.getByTestId("choose-sources"), "onChange", false);
    await fireEvent.press(screen.getByTestId("sync-choose-on"));
    await waitFor(() => expect(turnOn).toHaveBeenCalledWith(HOME, ["appearance", "notifications", "notes"]));
  });

  it("pauses when the source picked is signed out, and never deletes on another one", async () => {
    const { shell, setChoice, call, hostedCall } = shellWith(true, { hosted: true, homeSignedOut: true });
    await show(shell);
    expect(screen.getByText(/Sync paused: sign in to Home again/)).toBeTruthy();
    expect(screen.queryByText(/Syncs through Cadenza Hosted/)).toBeNull();
    expect(screen.queryByTestId("sync-stop-everywhere")).toBeNull();
    await fireEvent.press(screen.getByTestId("sync-stop-here"));
    expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ on: false }));
    expect(hostedCall).not.toHaveBeenCalled();
    expect(call).not.toHaveBeenCalled();
  });

  it("stops everywhere by deleting what was synced", async () => {
    const { shell, setChoice, call } = shellWith(true);
    await show(shell);
    await fireEvent.press(screen.getByRole("button", { name: "Stop and delete synced copy" }));
    expect(screen.getByText("Stop syncing and delete synced settings on Home?")).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("synced-settings-clear");
    await fireEvent.press(screen.getByText("Stop and delete"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("synced-settings-clear"));
    expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ on: false }));
  });
});
