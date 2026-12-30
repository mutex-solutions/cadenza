import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { SYNC_OFF } from "@cadenza/app-state";
import { PlainError } from "@cadenza/app-transport";
import { ShellContext, type Shell } from "../../app/shell";
import { screenReaderProblems } from "../../test/a11y";
import { SafeArea } from "../../test/safeArea";
import { SyncPage } from "./SyncPage";

const HOME = "http://192.168.1.5:20123";
const HOSTED = "https://cadenza.mutex.solutions";
const ALL = ["appearance", "notifications", "sources", "notes"];
type Call = (...a: unknown[]) => Promise<unknown>;

async function show(
  on: boolean,
  opts: {
    appearanceOnly?: boolean;
    asks?: boolean | Promise<boolean>;
    hosted?: boolean;
    duplicate?: boolean;
    homeOut?: boolean;
    unanswered?: boolean;
    last?: number;
  } = {},
) {
  const call = jest.fn<Call>().mockResolvedValue(undefined);
  const hostedCall = jest.fn<Call>().mockResolvedValue(undefined);
  const setChoice = jest.fn();
  const nav = jest.fn();
  const cancel = jest.fn();
  const turnOn = jest.fn(async (_through: string, _categories: string[]) => opts.asks ?? false);
  const join = jest.fn(async (_mode: string) => undefined);
  const home = { source: { id: "home", name: "Home", url: HOME, addedAt: 0 }, signedIn: !opts.homeOut, client: { call } };
  const hosted = { source: { id: "hosted", name: "Hosted", url: HOSTED, addedAt: 0 }, signedIn: true, client: { call: hostedCall } };
  if (opts.duplicate) Object.assign(hosted.source, { name: "Home", url: "https://home.test:9090" });
  const conns = opts.hosted ? { home, hosted } : { home };
  const choice = {
    ...SYNC_OFF,
    categories: opts.appearanceOnly ? ["appearance"] : SYNC_OFF.categories,
    on,
    through: on ? HOME : "",
    joined: on && !opts.unanswered,
  };
  const shell = {
    nav,
    sources: { conns, list: Object.values(conns).map((c) => c.source) },
    settingsSync: { choice, last: opts.last ?? 0, setChoice, syncNow: jest.fn(), turnOn, join, cancel },
  } as unknown as Shell;
  const view = await render(
    <ShellContext.Provider value={shell}>
      <SafeArea>
        <SyncPage />
      </SafeArea>
    </ShellContext.Provider>,
  );
  return { nav, setChoice, call, hostedCall, turnOn, join, cancel, view };
}
const press = (id: string) => fireEvent.press(screen.getByTestId(id));

describe("Settings sync", () => {
  it("is one switch while off, and turns on through the signed-in source with every category", async () => {
    const { turnOn } = await show(false);
    expect(screen.getAllByRole("switch")).toHaveLength(1);
    expect(screen.queryByTestId("sync-through")).toBeNull();
    await press("settings-sync");
    expect(turnOn).toHaveBeenCalledWith(HOME, ALL);
    expect(screen.queryByTestId("sync-join")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("mentions no server lists when syncing only appearance", async () => {
    await show(false, { asks: true, appearanceOnly: true });
    await press("settings-sync");
    expect(screen.getByText(/has settings from another device\.$/)).toBeTruthy();
  });

  it("asks whose settings to use the first time, and joins with the answer", async () => {
    const { join } = await show(false, { asks: true });
    await press("settings-sync");
    // The whole question, however large the text: the title has no last line.
    expect((await screen.findByRole("header", { name: "Which settings?" })).props.numberOfLines).toBeUndefined();
    expect(screen.getByText(/has settings from another device\. Both server lists will be combined\.$/)).toBeTruthy();
    await fireEvent.press(screen.getByText("Use synced settings"));
    await waitFor(() => expect(join).toHaveBeenCalledWith("theirs"));
  });

  it("stays off when nobody answers whose settings to use", async () => {
    const { join, setChoice } = await show(false, { asks: true });
    await press("settings-sync");
    await fireEvent.press(await screen.findByRole("button", { name: "Cancel" }));
    expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ on: false, joined: false }));
    expect(join).not.toHaveBeenCalled();
  });

  it.each(["closed", "away"])("goes on as before when the question about one category more is %s", async (how) => {
    const away = how === "away";
    const { setChoice, turnOn } = await show(true, { appearanceOnly: true, asks: !away });
    if (away) turnOn.mockRejectedValueOnce(new Error("away"));
    await press("sync-notes");
    expect(turnOn).toHaveBeenCalledWith(HOME, ["appearance", "notes"]);
    if (!away) await fireEvent.press(screen.getByLabelText("Cancel"));
    expect(setChoice).toHaveBeenLastCalledWith({ on: true, joined: true, through: HOME, categories: ["appearance"] });
  });

  it("asks whose settings to use for sync chosen while adding the source", async () => {
    const { turnOn, join } = await show(true, { asks: true, unanswered: true });
    expect(await screen.findByText("Which settings?")).toBeTruthy();
    expect(turnOn).toHaveBeenCalledTimes(1);
    expect(turnOn).toHaveBeenCalledWith(HOME, ALL);
    await fireEvent.press(screen.getByText("Use this phone's"));
    await waitFor(() => expect(join).toHaveBeenCalledWith("mine"));
  });

  it("keeps the categories and server still until a resumed start answers", async () => {
    let fail!: (e: Error) => void;
    const asks = new Promise<boolean>((_, reject) => (fail = reject));
    const { setChoice } = await show(true, { hosted: true, unanswered: true, asks });
    await press("sync-appearance");
    expect(setChoice).not.toHaveBeenCalled();
    expect(screen.getByTestId("sync-through")).toBeDisabled();
    fail(new PlainError("Try again later."));
    expect(await screen.findByText("Try again later.")).toBeTruthy();
    expect(screen.getByTestId("settings-sync")).toBeEnabled();
  });

  it("waits for the sign-in before asking, when the source chosen is signed out", async () => {
    const { turnOn } = await show(true, { asks: true, unanswered: true, homeOut: true });
    expect(screen.getByTestId("sync-paused")).toBeTruthy();
    expect(turnOn).not.toHaveBeenCalled();
  });

  it("lists what syncs, through which source and when it last did", async () => {
    const { setChoice } = await show(true, { last: Date.now() });
    for (const name of ["Appearance", "Notifications", "Note privacy", "Server list"]) {
      expect(screen.getByRole("switch", { name })).toBeChecked();
    }
    expect(screen.getByLabelText("Last synced, Just now")).toBeTruthy();
    // The only one: there is nothing to choose.
    expect(screen.queryByRole("button", { name: "Server, Home" })).toBeNull();
    expect(screen.getByLabelText("Server, Home")).toBeTruthy();
    await press("sync-notifications");
    expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ categories: ["appearance", "sources", "notes"] }));
    expect(screenReaderProblems()).toEqual([]);
  });

  it("moves to another source", async () => {
    const { turnOn } = await show(true, { hosted: true });
    await press("sync-through");
    expect(screen.getByRole("radio", { name: "Home" })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: "Hosted" }));
    await waitFor(() => expect(turnOn).toHaveBeenCalledWith(HOSTED, ALL));
  });

  it("with two sources, asks which one before sending anything", async () => {
    const { turnOn } = await show(false, { hosted: true });
    await press("settings-sync");
    expect(turnOn).not.toHaveBeenCalled();
    expect(screen.getAllByRole("radio", { checked: false })).toHaveLength(2);
    await fireEvent.press(screen.getByRole("radio", { name: "Home" }));
    await waitFor(() => expect(turnOn).toHaveBeenCalledWith(HOME, ALL));
    expect(screen.queryByTestId("sync-choose")).toBeNull();
  });

  it("pauses when the source picked is signed out, leads to its sign-in, and never deletes on another one", async () => {
    const { setChoice, call, hostedCall, nav } = await show(true, { hosted: true, homeOut: true });
    expect(screen.getByLabelText("Server, Home")).toBeTruthy();
    expect(screen.getByTestId("sync-delete")).toBeDisabled();
    await press("sync-paused-fix");
    expect(nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source", url: HOME, trusted: true } });
    await press("settings-sync");
    expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ on: false }));
    expect(hostedCall).not.toHaveBeenCalled();
    expect(call).not.toHaveBeenCalled();
  });

  it("stops everywhere by deleting what was synced, after asking, and says why when it can't", async () => {
    const { setChoice, call } = await show(true);
    await press("sync-delete");
    expect(screen.getByRole("header", { name: "Delete synced copy?" }).props.numberOfLines).toBeUndefined();
    expect(
      screen.getByText(
        "This phone stops syncing. The copy on Home (192.168.1.5:20123) is deleted. Other devices keep their settings and can sync them back.",
      ),
    ).toBeTruthy();
    expect(screen.getByRole("button", { name: "Keep syncing" })).toBeTruthy();
    expect(call).not.toHaveBeenCalled();
    call.mockRejectedValueOnce(new PlainError("Offline"));
    await fireEvent.press(screen.getByText("Stop and delete"));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(setChoice).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByText("Stop and delete"));
    await waitFor(() => expect(setChoice).toHaveBeenCalledWith(expect.objectContaining({ on: false, joined: false })));
    expect(call).toHaveBeenCalledWith("synced-settings-clear");
  });
});

it("names the current server and both sync choices by address for matching names", async () => {
  await show(true, { hosted: true, duplicate: true });
  expect(screen.getByTestId("sync-through").props.accessibilityLabel).toContain("192.168.1.5:20123");
  await press("sync-through");
  expect(screen.getByRole("radio", { name: /Home.*192.168.1.5:20123/ })).toBeChecked();
  expect(screen.getByRole("radio", { name: /Home.*home.test:9090/ })).toBeTruthy();
});

it("cancelling a change of source keeps the previous one", async () => {
  const { setChoice } = await show(true, { hosted: true, asks: true });
  await press("sync-through");
  await fireEvent.press(screen.getByRole("radio", { name: "Hosted" }));
  await fireEvent.press(screen.getByLabelText("Cancel"));
  expect(setChoice).toHaveBeenLastCalledWith({ on: true, through: HOME, joined: true, categories: ALL });
});

it("leaving the question about another source cancels the change without joining", async () => {
  const { cancel, join, view } = await show(true, { hosted: true, asks: true });
  await press("sync-through");
  await fireEvent.press(screen.getByRole("radio", { name: "Hosted" }));
  expect(screen.getByTestId("sync-join-theirs")).toBeTruthy();
  expect(cancel).not.toHaveBeenCalled();
  await view.unmount();
  expect(cancel).toHaveBeenCalledTimes(1);
  expect(join).not.toHaveBeenCalled();
});
