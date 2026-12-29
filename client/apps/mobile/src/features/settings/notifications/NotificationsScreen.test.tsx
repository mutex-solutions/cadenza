// The page with what the phone really keeps (sourceStore) and servers that answer from memory; only the phone's own
// notification module is a fake, one that registers and pauses as the real one does.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, within } from "@testing-library/react-native";
import { AppState, Dimensions, StyleSheet } from "react-native";
import { ApiError } from "@cadenza/app-transport";
import type { Sources } from "../../../app/useSources";
import { FORM_MAX_WIDTH } from "../../../lib/layout";
import { NotAllowed } from "../../../lib/notifyAsk";
import { dropOwed, sendNotifySettings } from "../../../lib/notifySettings";
import type { SourceStore } from "../../../lib/sourceStore";
import { askPermission, enableNotifications, ensureNotifications, openPhoneSettings, pushProblem } from "../../../native/notifications";
import { screenReaderProblems } from "../../../test/a11y";
import { changesSent } from "../../../test/changesSent";
import { aNotifyPhone, DEFAULTS, type NotifyPhone, type NotifyServer } from "../../../test/notifyPhone";
import { aSource, shellOf } from "../../../test/shellSources";
import { textAt } from "../../../test/textSize";
import { NotificationsRow } from "../NotificationsRow";
import { NotificationsScreen } from "./NotificationsScreen";

jest.mock("../../../native/notifications", () => ({
  askPermission: jest.fn(),
  enableNotifications: jest.fn(),
  disableNotifications: jest.fn(),
  ensureNotifications: jest.fn(),
  onTestArrived: jest.fn(),
  openPhoneSettings: jest.fn(),
  pushProblem: jest.fn(),
  systemLimit: jest.fn(),
  testsShown: jest.fn(async () => []),
}));

const HOME = aSource("http://homelab.local", "homelab");
const WORK = aSource("https://work.example", "Work");
const NOW = Date.UTC(2026, 11, 28, 5);

let store: SourceStore;
let home: NotifyServer;
let work: NotifyServer;
let limit: NotifyPhone["limit"];
let arrive: NotifyPhone["arrive"];

const REFUSED = { blocked: true, why: "Blocked by iOS" };

beforeEach(() => {
  jest.useFakeTimers({ now: NOW });
  textAt(1);
  ({ store, home, work, limit, arrive } = aNotifyPhone());
});
afterEach(() => {
  jest.useRealTimers();
  textAt(2);
});

const settle = () => act(async () => void (await jest.advanceTimersByTimeAsync(0)));

/** The page on a phone signed in to these; on: where notifications are on already. */
async function show(list = [HOME], o: { on?: (typeof HOME)[]; signedIn?: (typeof HOME)[]; row?: boolean } = {}) {
  for (const s of o.on ?? list) {
    if (await store.getDevice(s.id)) continue;
    await store.setDevice(s.id, { deviceId: `at-${s.name}`, route: "relay", relayServer: s === HOME ? "relay-home" : "relay-work" });
    (s === HOME ? home : work).at.phones.add(`at-${s.name}`);
  }
  const { shell, Wrapper } = shellOf(list, { signedIn: (o.signedIn ?? list).map((s) => s.id), over: { store } });
  const conns = (shell.sources as unknown as Sources).conns;
  for (const s of list) Object.assign(conns[s.id]!, { client: (s === HOME ? home : work).client });
  await render(o.row ? <NotificationsRow onPress={() => undefined} testID="row-notifications" /> : <NotificationsScreen />, {
    wrapper: Wrapper,
  });
  await settle();
  return shell;
}
const leave = async () => void (await screen.unmount());
const press = async (what: Parameters<typeof fireEvent.press>[0]) => {
  await fireEvent.press(what);
  await settle();
};
const toggle = (name: string) => screen.getByRole("switch", { name });
const row = async (...a: Parameters<typeof show>) => {
  await show(a[0], { ...a[1], on: [], row: true });
  const said = screen.getByTestId("row-notifications").props.accessibilityLabel as string;
  await leave();
  return said.replace("Notifications, ", "");
};

describe("Allow notifications", () => {
  it("with one source is the phone's switch: off tells the server, on registers again", async () => {
    await show();
    expect(toggle("Allow notifications")).toBeChecked();
    expect(screen.queryByRole("switch", { name: /homelab/ })).toBeNull();
    await press(toggle("Allow notifications"));
    expect(toggle("Allow notifications")).not.toBeChecked();
    expect(home.at.phones.size).toBe(0);
    expect(await store.notificationsOff()).toBe(true);
    expect(screenReaderProblems()).toEqual([]);
    await press(toggle("Allow notifications"));
    expect(toggle("Allow notifications")).toBeChecked();
    expect(home.at.phones.size).toBe(1);
  });

  it("pauses every source, and each keeps its own choice", async () => {
    await show([HOME, WORK], { on: [HOME] });
    await press(toggle("Allow notifications"));
    for (const name of ["Notifications, homelab", "Notifications, Work"]) expect(toggle(name)).toBeDisabled();
    expect(toggle("Notifications, homelab")).toBeChecked();
    expect(toggle("Notifications, Work")).not.toBeChecked();
    expect(screen.getByTestId("notify-test")).toBeDisabled();
    expect(home.at.phones.size).toBe(0);
    await press(toggle("Allow notifications"));
    expect([home.at.phones.size, work.at.phones.size]).toEqual([1, 0]);
    expect(toggle("Notifications, homelab")).toBeEnabled();
  });

  it("stays off when a source is left, comes back or is new, until the person says on", async () => {
    await show([HOME, WORK]);
    await press(toggle("Allow notifications"));
    await leave();
    await store.signOut(WORK.id);
    await show([HOME, WORK], { on: [], signedIn: [HOME] });
    expect(toggle("Allow notifications")).not.toBeChecked();
    await leave();
    await show([HOME, WORK], { on: [] });
    expect(toggle("Allow notifications")).not.toBeChecked();
    expect(toggle("Notifications, Work")).toBeChecked();
    expect([home.at.phones.size, work.at.phones.size]).toEqual([0, 0]);
  });

  it("says when a server couldn't be told to stop, and tells it with Retry", async () => {
    await show([HOME, WORK]);
    work.at.down = true;
    await press(toggle("Allow notifications"));
    expect(toggle("Allow notifications")).not.toBeChecked();
    expect(await store.getDevice(WORK.id)).not.toBeNull();
    work.at.down = false;
    await press(screen.getByRole("button", { name: "Retry, Work, Disconnected" }));
    expect(work.at.phones.size).toBe(0);
    expect(screen.queryByTestId(`fault-${WORK.id}`)).toBeNull();
  });
});

describe("one source among several", () => {
  it("goes on and off by itself", async () => {
    await show([HOME, WORK]);
    await press(toggle("Notifications, Work"));
    expect(toggle("Notifications, Work")).not.toBeChecked();
    expect([home.at.phones.size, work.at.phones.size]).toEqual([1, 0]);
    expect((await store.notifyKept(WORK.id)).answer).toBe("off");
    await press(toggle("Notifications, Work"));
    expect(work.at.phones.size).toBe(1);
    expect(toggle("Allow notifications")).toBeChecked();
  });
});

describe("what is wrong, with its one remedy", () => {
  const faults = () =>
    screen.queryAllByTestId(/^fault-(?!.*-fix$)/).map((f) =>
      within(f)
        .queryAllByText(/./)
        .map((t) => t.props.children)
        .join(" | "),
    );

  it("a server that lost this phone: Reconnect, then Reconnected", async () => {
    jest.mocked(ensureNotifications).mockRejectedValue(new ApiError("conflict", "no", 409));
    await show([HOME, WORK]);
    home.at.phones.clear();
    await leave();
    await show([HOME, WORK]);
    expect(faults()).toEqual(["Disconnected | Reconnect"]);
    await press(screen.getByRole("button", { name: "Reconnect, homelab, Disconnected" }));
    expect(faults()).toEqual(["Reconnected"]);
    expect(home.at.phones.size).toBe(1);
  });

  it("a relay out of reach matters only while this phone must register", async () => {
    jest.mocked(pushProblem).mockResolvedValue("relay");
    await show([HOME, WORK], { on: [HOME] });
    expect(faults()).toEqual(["Can't reach relay | Retry"]);
    expect(screen.getByRole("button", { name: "Retry, Work, Can't reach relay" })).toBeTruthy();
  });

  it("a server that can't send to phones: nothing to press here", async () => {
    jest.mocked(pushProblem).mockResolvedValue("nopush");
    await show();
    expect(faults()).toEqual(["Push not set up"]);
    expect(screen.getByTestId("notify-test")).toBeDisabled();
  });

  it("a server out of reach: Retry, and the rest of the page as it was", async () => {
    home.at.down = true;
    await show([HOME, WORK]);
    expect(faults()).toEqual(["Disconnected | Retry"]);
    expect(toggle("Quiet hours")).toBeEnabled();
    home.at.down = false;
    await press(screen.getByRole("button", { name: "Retry, homelab, Disconnected" }));
    expect(faults()).toEqual([]);
  });

  it("the phone's system: Settings, also from the switch", async () => {
    limit.now = REFUSED;
    const shell = await show();
    expect(faults()).toEqual(["Blocked by iOS | Settings"]);
    expect(toggle("Allow notifications")).not.toBeChecked();
    jest.mocked(openPhoneSettings).mockRejectedValueOnce(new Error("no"));
    await press(screen.getByRole("button", { name: "Settings, Blocked by iOS" }));
    expect(shell.toast).toHaveBeenCalledWith("Open iOS settings");
    await press(toggle("Allow notifications"));
    expect(openPhoneSettings).toHaveBeenCalledTimes(2);
    expect(enableNotifications).not.toHaveBeenCalled();
  });

  it("nobody was asked yet: no fault, and the switch asks", async () => {
    limit.now = { blocked: true, why: "", canAsk: true, untouched: true };
    await show([HOME], { on: [] });
    expect(faults()).toEqual([]);
    jest.mocked(enableNotifications).mockImplementationOnce(async () => {
      limit.now = REFUSED;
      throw new NotAllowed("no");
    });
    await press(toggle("Allow notifications"));
    expect(enableNotifications).toHaveBeenCalledTimes(1);
    expect(faults()).toEqual(["Blocked by iOS | Settings"]);
  });

  it("several servers, none chosen and nobody asked yet: the switch asks, then each server's own can be turned on", async () => {
    limit.now = { blocked: true, why: "", canAsk: true, untouched: true };
    await show([HOME, WORK], { on: [] });
    expect(toggle("Notifications, homelab")).toBeDisabled();
    jest.mocked(askPermission).mockImplementationOnce(async () => {
      limit.now = null;
    });
    await press(toggle("Allow notifications"));
    expect(toggle("Allow notifications")).toBeChecked();
    expect(enableNotifications).not.toHaveBeenCalled();
    await press(toggle("Notifications, homelab"));
    expect(toggle("Notifications, homelab")).toBeChecked();
    expect(toggle("Notifications, Work")).not.toBeChecked();
  });

  it("silent by the phone's own settings, and a build without push", async () => {
    limit.now = { blocked: false, why: "Silent" };
    await show();
    expect(faults()).toEqual(["Silent | Settings"]);
    await leave();
    limit.now = null;
    await store.clearDevice(HOME.id);
    jest.mocked(enableNotifications).mockRejectedValueOnce(new Error("Default FirebaseApp is not initialized"));
    await show([HOME], { on: [] });
    await press(toggle("Allow notifications"));
    expect(faults()).toEqual(["Unavailable here"]);
    expect(toggle("Allow notifications")).toBeDisabled();
  });
});

describe("one setting for every source", () => {
  const NIGHT = { on: true, start: "22:00", end: "07:00", tz: "UTC" };
  const quietOf = (...servers: NotifyServer[]) =>
    servers.map(({ at: { settings } }) => (settings.quiet.on ? `${settings.quiet.start}–${settings.quiet.end}` : "off"));
  const varies = (what: string) => screen.queryByRole("button", { name: `${what}, Varies by server` });
  const rows = () => screen.getAllByTestId(/^each-/).map((r) => r.props.accessibilityLabel as string);

  it("changes nothing when it is opened, read again or left, though the servers differ in everything", async () => {
    home.at.settings.quiet = { ...NIGHT };
    Object.assign(work.at.settings, { question: false, shows: "nothing" });
    const was = structuredClone([home.at.settings, work.at.settings]);
    await show([HOME, WORK]);
    await leave();
    await show([HOME, WORK]);
    for (const s of [home, work]) expect(changesSent(s.call)).toEqual([]);
    expect([home.at.settings, work.at.settings]).toEqual(was);
    expect(varies("Quiet hours")).toBeTruthy();
    expect(varies("Preview")).toBeTruthy();
    expect(varies("When an agent asks a question")).toBeTruthy();
    expect(varies("When an agent wants access")).toBeNull();
    // On while any of them has it.
    for (const name of ["Quiet hours", "When an agent asks a question"]) expect(toggle(name)).toBeChecked();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("registers nothing by being opened, also where a server lost this phone", async () => {
    await show([HOME, WORK]);
    home.at.phones.clear();
    await leave();
    await show([HOME, WORK]);
    await leave();
    await store.setNotificationsOff(true);
    await show([HOME, WORK]);
    expect(ensureNotifications).not.toHaveBeenCalled();
    expect([changesSent(home.call), changesSent(work.call)]).toEqual([[], []]);
  });

  it("names each server with its times; looking saves nothing, choosing one of them saves it at all", async () => {
    home.at.settings.quiet = { ...NIGHT };
    await show([HOME, WORK]);
    await press(varies("Quiet hours")!);
    expect(rows()).toEqual(["homelab. 22:00–07:00", "Work, Off"]);
    await press(screen.getByTestId("sheet-done"));
    expect(quietOf(home, work)).toEqual(["22:00–07:00", "off"]);
    await press(varies("Quiet hours")!);
    await press(screen.getByTestId(`each-${HOME.id}`));
    expect(quietOf(home, work)).toEqual(["22:00–07:00", "off"]);
    await press(screen.getByTestId("sheet-done"));
    expect(quietOf(home, work)).toEqual(["22:00–07:00", "22:00–07:00"]);
    expect(varies("Quiet hours")).toBeNull();
  });

  it("turns them off everywhere, and on with the times that show, never with a longer time made of several", async () => {
    home.at.settings.quiet = { ...NIGHT };
    work.at.settings.quiet = { ...NIGHT, start: "12:00", end: "13:00" };
    await show([HOME, WORK]);
    await press(toggle("Quiet hours"));
    expect(quietOf(home, work)).toEqual(["off", "off"]);
    await press(toggle("Quiet hours"));
    expect(screen.getByRole("button", { name: "Quiet hours, 22:00–07:00" })).toBeTruthy();
    expect(quietOf(home, work)).toEqual(["22:00–07:00", "22:00–07:00"]);
  });

  it("neither counts nor changes a server whose notifications are off on this phone", async () => {
    work.at.settings.quiet = { ...NIGHT };
    await show([HOME, WORK], { on: [HOME] });
    expect(toggle("Quiet hours")).not.toBeChecked();
    expect(varies("Quiet hours")).toBeNull();
    await press(toggle("Quiet hours"));
    await press(toggle("When an agent asks a question"));
    await press(screen.getByTestId("preview"));
    await press(screen.getByRole("radio", { name: "No names" }));
    expect(home.at.settings).toMatchObject({ question: false, shows: "nothing", quiet: { on: true } });
    expect(changesSent(work.call)).toEqual([]);
  });

  it("shows differing quiet hours without offering edits when no server notifies this phone", async () => {
    home.at.settings.quiet = { ...NIGHT };
    await show([HOME, WORK], { on: [] });
    await press(varies("Quiet hours")!);
    expect(screen.queryByLabelText("From")).toBeNull();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(rows()).toEqual(["homelab, 22:00–07:00", "Work, Off"]);
    await press(screen.getByTestId("sheet-done"));
    expect([changesSent(home.call), changesSent(work.call)]).toEqual([[], []]);
  });

  it("rests while no server notifies this phone", async () => {
    home.at.settings.quiet = { ...NIGHT };
    await show([HOME, WORK], { on: [] });
    expect(toggle("Quiet hours")).toBeDisabled();
    expect(screen.getByTestId("preview")).toBeDisabled();
    expect(toggle("When an agent asks a question")).toBeDisabled();
  });

  it("says for which server a change isn't saved, also after the app was closed, and never undoes it on its return", async () => {
    for (const s of [home, work]) s.at.settings.quiet = { ...NIGHT };
    await show([HOME, WORK]);
    work.at.down = true;
    await press(toggle("Quiet hours"));
    expect(quietOf(home, work)).toEqual(["off", "22:00–07:00"]);
    expect(screen.getByRole("button", { name: "Retry, Work, Couldn't save" })).toBeTruthy();
    expect(toggle("Quiet hours")).not.toBeChecked();
    await leave();
    // The server is back before the app has sent anything: the page says so and changes nothing itself.
    work.at.down = false;
    home.call.mockClear();
    work.call.mockClear();
    await show([HOME, WORK]);
    expect([changesSent(home.call), changesSent(work.call)]).toEqual([[], []]);
    expect(quietOf(home, work)).toEqual(["off", "22:00–07:00"]);
    expect(toggle("Quiet hours")).not.toBeChecked();
    await press(screen.getByRole("button", { name: "Retry, Work, Couldn't save" }));
    expect(quietOf(home, work)).toEqual(["off", "off"]);
    expect(screen.queryByText("Couldn't save")).toBeNull();
  });

  it("keeps Disconnected when the phone drops a change without contacting the server", async () => {
    await show([HOME, WORK]);
    work.at.down = true;
    await press(toggle("When an agent asks a question"));
    expect(screen.getByRole("button", { name: "Retry, Work, Couldn't save" })).toBeTruthy();
    work.call.mockClear();
    await act(async () => void (await dropOwed(store, WORK.id)));
    await settle();
    expect(work.call).not.toHaveBeenCalled();
    expect(screen.queryByText("Couldn't save")).toBeNull();
    expect(screen.queryByRole("button", { name: "Retry, Work, Disconnected" })).not.toBeNull();
  });

  it("clears Disconnected when a returning server takes the change while the page stays open", async () => {
    await show([HOME, WORK]);
    work.at.down = true;
    await press(toggle("When an agent asks a question"));
    expect(screen.getByRole("button", { name: "Retry, Work, Couldn't save" })).toBeTruthy();
    work.at.down = false;
    await act(async () => sendNotifySettings(store, WORK.id, work.client));
    await settle();
    expect(work.at.settings.question).toBe(false);
    expect(screen.queryByText("Disconnected")).toBeNull();
  });

  /** Holds one answer of a server, right or wrong, until it is let go. */
  const hold = (server: NotifyServer, what: string) => {
    const answer = server.call.getMockImplementation()!;
    let letGo = () => {};
    const gate = new Promise<void>((done) => (letGo = done));
    server.call.mockImplementation(async (name, opts) => {
      if (name === what) await gate;
      return answer(name, opts);
    });
    return async () => {
      letGo();
      await settle();
    };
  };

  it.each([
    ["its own log", () => work, "notifications"],
    ["another server", () => home, "notification-settings"],
  ])("stays saved when the server takes the change while the page still waits for %s", async (_, slow, what) => {
    await show([HOME, WORK]);
    work.at.down = true;
    await press(toggle("When an agent asks a question"));
    await leave();
    const letGo = hold(slow(), what);
    await show([HOME, WORK]);
    // Its settings couldn't be read; now it is back and takes what waited.
    work.at.down = false;
    await act(async () => sendNotifySettings(store, WORK.id, work.client));
    await settle();
    expect(work.at.settings.question).toBe(false);
    await letGo();
    expect(screen.queryByText("Couldn't save")).toBeNull();
    expect(screen.queryByText("Disconnected")).toBeNull();
  });

  it("says Disconnected when a server took the change and was gone again before the page could read it", async () => {
    await show([HOME, WORK]);
    work.at.down = true;
    await press(toggle("When an agent asks a question"));
    await leave();
    work.at.down = false;
    const letGo = hold(work, "notification-settings-change");
    const sent = sendNotifySettings(store, WORK.id, work.client);
    await show([HOME, WORK]);
    // The page's own reading waits for its turn behind the change.
    const stop = store.onNotifySettings((_, settled) => void (settled && (work.at.down = true)));
    await letGo();
    await act(() => sent);
    await settle();
    stop();
    expect(work.at.settings.question).toBe(false);
    expect(screen.queryByRole("button", { name: "Retry, Work, Disconnected" })).not.toBeNull();
  });

  it("leaves what somebody changed at a server that was away, and says that it varies", async () => {
    for (const s of [home, work]) s.at.settings.quiet = { ...NIGHT };
    await show([HOME, WORK]);
    work.at.down = true;
    await press(toggle("Quiet hours"));
    await press(toggle("When an agent publishes a page"));
    await leave();
    work.at.down = false;
    work.at.settings.quiet = { ...NIGHT, start: "20:00" };
    await show([HOME, WORK]);
    expect(varies("Quiet hours")).toBeTruthy();
    // What nobody else touched still waits for it.
    await press(screen.getByRole("button", { name: "Retry, Work, Couldn't save" }));
    expect(quietOf(home, work)).toEqual(["off", "20:00–07:00"]);
    expect(work.at.settings.publish).toBe(false);
  });

  it("what is pressed now counts, also over a change made elsewhere since the page was read", async () => {
    await show([HOME, WORK]);
    work.at.settings.quiet = { ...NIGHT, start: "20:00" };
    await press(toggle("Quiet hours"));
    expect(quietOf(home, work)).toEqual(["22:00–07:00", "22:00–07:00"]);
  });

  it("a choice to show more on a page that is behind saves nothing there, shows the newer one and says so", async () => {
    for (const s of [home, work]) s.at.settings.shows_rev = 5;
    const shell = await show([HOME, WORK]);
    await press(screen.getByTestId("preview"));
    // Another device chose "No names" at one of them while the sheet is open.
    Object.assign(work.at.settings, { shows: "nothing", private_titles: true, shows_rev: 6 });
    await press(screen.getByRole("radio", { name: /^Everything/ }));
    expect([home.at.settings.shows, work.at.settings.shows]).toEqual(["everything", "nothing"]);
    expect(within(screen.getByTestId("preview-sheet")).getByText("Not saved. Try again.")).toBeTruthy();
    expect(shell.toast).toHaveBeenCalledWith("Not saved. Try again.");
    expect(screen.queryByText("Couldn't save")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
    // Chosen again, on what the page shows now.
    home.at.settings.shows_rev = 6;
    await press(screen.getByRole("radio", { name: /^Everything/ }));
    expect([home.at.settings.shows, work.at.settings.shows]).toEqual(["everything", "everything"]);
    expect(screen.queryByText("Not saved. Try again.")).toBeNull();
  });

  it("a choice that waits stays one made on the page as it was, and so does another one pressed over it", async () => {
    home.at.settings.shows_rev = 5;
    await show();
    await press(screen.getByTestId("preview"));
    // Another device chose "No names"; the phone has read it, the page doesn't show it yet, and the server is gone.
    const seen = { ...home.at.settings, shows: "nothing" as const, private_titles: true, shows_rev: 6 };
    home.at.settings = seen;
    home.at.down = true;
    const owe = store.changeNotifySettings;
    jest.spyOn(store, "changeNotifySettings").mockImplementationOnce(async (id, signIn, change, origin) => {
      await owe(id, signIn, (k) => ({ ...k, seen }), "server");
      return owe(id, signIn, change, origin);
    });
    await press(screen.getByRole("radio", { name: /^Everything/ }));
    await press(screen.getByRole("radio", { name: /^Who and where/ }));
    home.at.down = false;
    await sendNotifySettings(store, HOME.id, home.client);
    await settle();
    expect(home.at.settings).toMatchObject({ shows: "nothing", shows_rev: 6 });
    expect(screen.getByRole("radio", { name: /^No names/ })).toBeChecked();
  });

  it("counts a server out of reach with what it had when last seen", async () => {
    work.at.settings.quiet = { ...NIGHT };
    await show([HOME, WORK]);
    await leave();
    work.at.down = true;
    await show([HOME, WORK]);
    expect(varies("Quiet hours")).toBeTruthy();
  });

  it("names what each server sends and shows, and one choice goes to all", async () => {
    Object.assign(work.at.settings, { question: false, shows: "nothing" });
    await show([HOME, WORK]);
    await press(varies("When an agent asks a question")!);
    expect(rows()).toEqual(["homelab, On", "Work, Off"]);
    await press(screen.getByTestId("sheet-done"));
    await press(screen.getByTestId("preview"));
    expect(rows()).toEqual(["homelab, Who and where", "Work, No names"]);
    for (const r of screen.getAllByRole("radio")) expect(r).not.toBeChecked();
    expect(screenReaderProblems()).toEqual([]);
    await press(screen.getByRole("radio", { name: /^Who and where/ }));
    expect([home.at.settings.shows, work.at.settings.shows]).toEqual(["who", "who"]);
    expect(home.at.settings.question).toBe(true);
    expect(work.at.settings.question).toBe(false);
  });

  it("compares times of several time zones in this phone's", async () => {
    home.at.settings.quiet = { ...NIGHT, tz: "Asia/Tokyo" };
    work.at.settings.quiet = { ...NIGHT, tz: "Europe/Berlin" };
    await show([HOME, WORK]);
    await press(varies("Quiet hours")!);
    expect(new Set(rows().map((r) => r.replace(/^\w+\. /, ""))).size).toBe(2);
  });

  it("the row is the switch; the times open beside it", async () => {
    await show([HOME, WORK]);
    expect(screen.queryByRole("button", { name: /^Quiet hours/ })).toBeNull();
    await press(toggle("Quiet hours"));
    for (const s of [home, work]) expect(s.at.settings.quiet).toMatchObject({ on: true, start: "22:00", end: "07:00" });
    await press(screen.getByRole("button", { name: "Quiet hours, 22:00–07:00" }));
    await fireEvent.press(screen.getByRole("button", { name: "From, Later" }));
    await fireEvent.changeText(screen.getByLabelText("Until"), "2230");
    expect(screen.getByText("Choose two different times")).toBeTruthy();
    expect(screen.getByTestId("sheet-done")).toBeDisabled();
    await fireEvent.changeText(screen.getByLabelText("Until"), "6:4");
    expect(screen.getByText("Use 24-hour time, like 22:00")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Until"), "06:15");
    expect(screenReaderProblems()).toEqual([]);
    await press(screen.getByTestId("sheet-done"));
    for (const s of [home, work]) expect(s.at.settings.quiet).toMatchObject({ start: "22:30", end: "06:15" });
    expect(screen.queryByTestId("quiet-sheet")).toBeNull();
  });

  it("says where a change didn't arrive, and sends it with Retry", async () => {
    await show([HOME, WORK]);
    work.call.mockImplementationOnce(async () => Promise.reject(new ApiError("internal", "no", 500)));
    await press(toggle("When an agent publishes a page"));
    expect([home.at.settings.publish, work.at.settings.publish]).toEqual([false, true]);
    await press(screen.getByRole("button", { name: "Retry, Work, Couldn't save" }));
    expect(work.at.settings.publish).toBe(false);
    expect(toggle("When an agent publishes a page")).not.toBeChecked();
    expect(screen.queryByText("Couldn't save")).toBeNull();
  });

  it("says in Preview who carries the names, on the screen and aloud", async () => {
    await show();
    await press(screen.getByTestId("preview"));
    expect(screen.getByText("Names go through our relay and Apple")).toBeTruthy();
    // The example is anybody's computer; aloud, the choice itself says what it shows.
    expect(screen.getAllByText("On laptop", { includeHiddenElements: true }).length).toBeGreaterThan(0);
    await press(screen.getByRole("radio", { name: "Everything. Names and questions go through our relay and Apple" }));
    expect(home.at.settings).toMatchObject({ shows: "everything", private_titles: false });
    await press(screen.getByRole("radio", { name: "No names" }));
    expect(screen.queryByText(/go through/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("offers an older server only what it can keep", async () => {
    home.at.settings = { ...DEFAULTS, shows: undefined };
    home.at.older = true;
    await show();
    expect(screen.getByRole("button", { name: "Preview, No names" })).toBeTruthy();
    await press(screen.getByTestId("preview"));
    expect(screen.getAllByRole("radio").map((r) => r.props.accessibilityLabel)).toEqual([
      "No names",
      "Everything. Names and questions go through our relay and Apple",
    ]);
    await press(screen.getByRole("radio", { name: /^Everything/ }));
    expect(home.at.settings.private_titles).toBe(false);
  });
});

describe("Test all devices", () => {
  const button = () => screen.getByTestId("notify-test").props.accessibilityLabel ?? "Test all devices";
  const after = (ms: number) => act(async () => void (await jest.advanceTimersByTimeAsync(ms)));

  it("says Arrived only when the tests reached this phone, and Recent has both at once", async () => {
    await show([HOME, WORK]);
    expect(screen.queryByTestId("recent")).toBeNull();
    await press(screen.getByTestId("notify-test"));
    expect(button()).toBe("Waiting… 1\u00a0s");
    await after(1000);
    expect(button()).toBe("Waiting… 2\u00a0s");
    await arrive("relay-home");
    await after(1000);
    expect(button()).toBe("Waiting… 3\u00a0s");
    await arrive("relay-work");
    await settle();
    expect(button()).toBe("homelab · Arrived in 1\u00a0s, Work · Arrived in 2\u00a0s");
    expect(screen.getByRole("button", { name: "Recent, 2" })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("No reply takes the button's place: Reconnect registers anew and tests again", async () => {
    await show();
    await press(screen.getByTestId("notify-test"));
    await after(10_000);
    expect(screen.queryByTestId("notify-test")).toBeNull();
    const registered = [...home.at.phones][0];
    await press(screen.getByRole("button", { name: "Reconnect, No reply in 10\u00a0s" }));
    expect([...home.at.phones]).not.toEqual([registered]);
    await arrive("relay-home");
    await settle();
    expect(button()).toBe("Arrived in 1\u00a0s");
    expect(screen.getByRole("button", { name: "Recent, 2" })).toBeTruthy();
  });

  it("Send failed has Retry, and its line keeps the server's name after signing out", async () => {
    home.at.noTest = true;
    await show([HOME, WORK]);
    await press(screen.getByTestId("notify-test"));
    await arrive("relay-work");
    await settle();
    expect(screen.getByRole("button", { name: "Retry, homelab, Send failed" })).toBeTruthy();
    await leave();
    await store.signOut(HOME.id);
    await show([HOME, WORK], { on: [], signedIn: [WORK] });
    await press(screen.getByTestId("recent"));
    expect(screen.getByLabelText("Test, homelab · Just now · Send failed")).toBeTruthy();
    expect(screen.getByLabelText("Test, Work · Just now")).toBeTruthy();
  });

  it("claims nothing when the person left the app meanwhile and no test is found", async () => {
    const listeners = new Set<(s: string) => void>();
    jest.spyOn(AppState, "addEventListener").mockImplementation((_t, f) => {
      listeners.add(f as (s: string) => void);
      return { remove: () => listeners.delete(f as (s: string) => void) } as unknown as ReturnType<typeof AppState.addEventListener>;
    });
    await show();
    await press(screen.getByTestId("notify-test"));
    await act(async () => [...listeners].forEach((f) => f("background")));
    await after(10_000);
    expect(button()).toBe("Test all devices");
    expect(screen.queryByTestId("recent")).toBeNull();
    jest.mocked(AppState.addEventListener).mockRestore();
  });
});

describe("Recent", () => {
  it("lists what came, newest first, with its server only where there are several", async () => {
    const entry = { id: "n1", device: "at-homelab", provider: "relay", body: "", status: "sent" };
    home.at.log = [
      {
        ...entry,
        kind: "request",
        title: "Claude Code wants access",
        created_at: NOW - 3 * 3_600_000,
        status: "failed",
        error: "device no longer registered; disabled",
      },
    ];
    work.at.log = [{ ...entry, device: "at-Work", kind: "question", title: "Claude Code asks a question", created_at: NOW - 12 * 60_000 }];
    await show([HOME, WORK]);
    await press(screen.getByRole("button", { name: "Recent, 2" }));
    const sheet = within(screen.getByTestId("recent-sheet"));
    expect(sheet.getAllByLabelText(/ · /).map((x) => x.props.accessibilityLabel)).toEqual([
      "Claude Code asks a question, Work · 12\u00a0min",
      "Claude Code wants access, homelab · 3\u00a0h · Disconnected",
    ]);
    await leave();
    await show([HOME]);
    await press(screen.getByTestId("recent"));
    expect(screen.getByLabelText("Claude Code wants access, 3\u00a0h · Disconnected")).toBeTruthy();
  });
});

describe("the row in Settings", () => {
  it("says in one word whether they reach this phone", async () => {
    expect(await row([HOME])).toBe("Off");
    await store.setDevice(HOME.id, { deviceId: "h", route: "relay" });
    home.at.phones.add("h");
    expect(await row([HOME])).toBe("On");
    expect(await row([HOME, WORK])).toBe("1 of 2 on");
    home.at.settings = { ...DEFAULTS, question: false, review: false, request: false, publish: false };
    expect(await row([HOME])).toBe("None selected");
    jest.mocked(pushProblem).mockResolvedValue("nopush");
    expect(await row([HOME])).toBe("Not working");
    jest.mocked(pushProblem).mockResolvedValue(null);
    // Out of reach for the moment, the server still has this phone.
    home.at.settings = DEFAULTS;
    expect(await row([HOME])).toBe("On");
    home.at.down = true;
    expect(await row([HOME])).toBe("On");
    home.at.down = false;
    limit.now = REFUSED;
    expect(await row([HOME])).toBe("Blocked");
    limit.now = null;
    await store.setNotificationsOff(true);
    expect(await row([HOME])).toBe("Off");
  });
});

describe("large text and Fold widths", () => {
  it("keeps the page a column in the middle of an open Fold", async () => {
    await show();
    const { contentContainerStyle } = screen.getByTestId("notifications").props;
    expect(StyleSheet.flatten(contentContainerStyle)).toMatchObject({ width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" });
  });

  it("keeps Quiet hours readable on a narrow phone before the large text cutoff", async () => {
    const window = Dimensions.get("window");
    Dimensions.set({ window: { ...window, width: 320, fontScale: 1.15 } });
    try {
      home.at.settings.quiet.on = true;
      await show();
      expect(screen.getByTestId("quiet-times")).toHaveStyle({ flexBasis: "100%" });
    } finally {
      await leave();
      Dimensions.set({ window });
    }
  });

  /** What the label gets beside the times, as wide as the app's letters are: 0.6 of their size each. */
  const besideTimes = async (width: number) => {
    const window = Dimensions.get("window");
    Dimensions.set({ window: { ...window, width, fontScale: 1 } });
    try {
      home.at.settings.quiet.on = true;
      await show();
      const { paddingHorizontal, gap, flexBasis } = StyleSheet.flatten(screen.getByTestId("quiet-times").props.style);
      const times = 2 * paddingHorizontal + "22:00–07:00".length * 0.6 * 15 + gap + 18;
      // Page padding, card border, row padding, switch and two gaps.
      return { room: width - 2 * (16 + 1 + 16) - 51 - 2 * 8 - times, paddingHorizontal, gap, below: flexBasis === "100%" };
    } finally {
      await leave();
      Dimensions.set({ window });
    }
  };

  it("keeps Quiet hours on one line beside its times on a phone 360 wide, and others as they were", async () => {
    const small = await besideTimes(360);
    expect(small.below).toBe(false);
    expect(small.room).toBeGreaterThan("Quiet hours".length * 0.6 * 16);
    for (const width of [390, 412]) expect(await besideTimes(width)).toMatchObject({ paddingHorizontal: 4, gap: 6, below: false });
  });

  it.each([320, 356, 360, 390, 412])("never breaks Quiet hours between its words on a phone %i wide, at any text size", async (width) => {
    const window = Dimensions.get("window");
    const label = "Quiet hours".length * 0.6 * 16;
    try {
      for (const servers of [[HOME], [HOME, WORK]]) {
        for (const fontScale of [0.875, 1, 1.125, 1.3, 1.5, 2, 2.25, 3.571 * 1.125]) {
          Dimensions.set({ window: { ...window, width, fontScale } });
          home.at.settings.quiet = { ...home.at.settings.quiet, on: true, start: servers.length > 1 ? "21:00" : "22:00", end: "07:00" };
          work.at.settings.quiet = { ...work.at.settings.quiet, on: true, start: "22:00", end: "07:00" };
          await show(servers);
          const times = screen.queryByTestId("quiet-times");
          const t = times ? StyleSheet.flatten(times.props.style) : undefined;
          const title = screen.getByText("Quiet hours", { includeHiddenElements: true });
          const wraps = StyleSheet.flatten(title.parent!.props.style).flexWrap === "wrap";
          const line = width - 2 * (16 + 1 + 16);
          const timeWidth = t ? 2 * t.paddingHorizontal + t.gap + (11 * 0.6 * 15 + 18) * fontScale : 0;
          const below = t?.flexBasis === "100%";
          if (below) expect(wraps).toBe(true);
          const room = line - 51 - 8 - (t && !below ? 8 + timeWidth : 0);
          if (room < label * fontScale) {
            expect(wraps).toBe(true);
            // Yoga skips measuring a lone child that both grows and shrinks, even in a wrapping row.
            const style = StyleSheet.flatten(title.props.style);
            expect(style.flex ?? 0).toBe(0);
            expect(style.flexShrink ?? 0).toBe(0);
          }
          if (line < label * fontScale) expect(title.props).toMatchObject({ adjustsFontSizeToFit: true, numberOfLines: 1 });
          if (timeWidth > line) {
            const range = screen.getByText("22:00–07:00");
            expect(range).toHaveStyle({ flexShrink: 1 });
            expect(range.props).toMatchObject({ adjustsFontSizeToFit: true, numberOfLines: 1 });
          }
          expect(!!times).toBe(servers.length === 1);
          if (servers.length > 1) expect(screen.getByTestId("quiet-varies")).toBeTruthy();
          await leave();
        }
      }
    } finally {
      Dimensions.set({ window });
    }
  });

  it("leaves no space for hidden times when quiet hours vary by server", async () => {
    home.at.settings.quiet = { ...home.at.settings.quiet, on: true, start: "21:00" };
    await show([HOME, WORK]);
    expect(screen.getByTestId("quiet-varies")).toBeTruthy();
    expect(screen.queryByTestId("quiet-times", { includeHiddenElements: true }) === null).toBe(true);
  });

  it("puts what doesn't fit under the words instead of beside them", async () => {
    textAt(2);
    home.at.settings.quiet.on = true;
    work.at.settings.quiet.on = true;
    await show([HOME, WORK]);
    const times = StyleSheet.flatten(screen.getByTestId("quiet-times").props.style);
    expect(times).toMatchObject({ flexBasis: "100%" });
    expect(screenReaderProblems()).toEqual([]);
  });
});

describe("every state of the drawing", () => {
  const BOTH = [HOME, WORK];
  const ALLOW = "Allow notifications";
  const EACH = [ALLOW, "Notifications, homelab", "Notifications, Work"];
  // Who is on this phone, who of them is signed in, the switches, and whether homelab's trouble shows.
  it.each([
    ["one server", [HOME], [HOME], [ALLOW]],
    ["two servers", BOTH, BOTH, EACH],
    ["two, homelab signed out", BOTH, [WORK], [ALLOW]],
    ["two, Work signed out", BOTH, [HOME], [ALLOW]],
    ["two, both signed out", BOTH, [], []],
    ["two, homelab removed", [WORK], [WORK], [ALLOW]],
    ["two, Work removed", [HOME], [HOME], [ALLOW]],
  ])("%s", async (_, list, signedIn, switches) => {
    const shown = () => ({
      switches: screen
        .queryAllByRole("switch")
        .map((x) => x.props.accessibilityLabel as string)
        .filter((x) => EACH.includes(x)),
      faults: screen.queryAllByTestId(/^fault-(?!.*-fix$)/).map((f) => within(f).queryAllByText(/./)[0]?.props.children),
      test: screen.getByTestId("notify-test").props.accessibilityState.disabled ? "rests" : "ready",
      system: !!screen.getByTestId("system-settings"),
    });
    const home$ = signedIn.includes(HOME);
    const others = signedIn.some((s) => s !== HOME);
    const see = async (faults: string[], ready: boolean) => {
      await show(list, { on: signedIn, signedIn });
      expect(shown()).toEqual({ switches, faults, test: ready ? "ready" : "rests", system: true });
      expect(screenReaderProblems()).toEqual([]);
      await leave();
    };
    await see([], signedIn.length > 0);
    limit.now = REFUSED;
    await see(["Blocked by iOS"], false);
    limit.now = null;
    jest.mocked(pushProblem).mockImplementation(async (client) => (client === home.client ? "nopush" : null));
    await see(home$ ? ["Push not set up"] : [], others);
    // Lost by the server, and it takes no registration.
    home.at.phones.clear();
    jest.mocked(ensureNotifications).mockRejectedValue(new ApiError("conflict", "no", 409));
    jest.mocked(pushProblem).mockImplementation(async (client) => (client === home.client ? "relay" : null));
    await see(home$ ? ["Can't reach relay"] : [], others);
    jest.mocked(pushProblem).mockResolvedValue(null);
    await see(home$ ? ["Disconnected"] : [], others);
    await store.setNotificationsOff(true);
    await show(list, { on: [], signedIn });
    expect(shown()).toMatchObject({ switches, test: "rests" });
    if (switches.length) expect(toggle(ALLOW)).not.toBeChecked();
  });
});
