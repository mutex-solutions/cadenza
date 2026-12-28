import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { AppState } from "react-native";
import type { SyncState } from "@cadenza/app-transport";
import { oweNotifySettings, readNotifySettings } from "../lib/notifySettings";
import { changesSent } from "../test/changesSent";
import { aNotifyPhone, type NotifyPhone } from "../test/notifyPhone";
import { Text } from "../ui/Text";
import type { SourceConn } from "./connections";
import { useOwedNotifySettings } from "./useOwedNotifySettings";

jest.mock("../native/notifications", () => ({
  enableNotifications: jest.fn(),
  disableNotifications: jest.fn(),
  ensureNotifications: jest.fn(),
  onTestArrived: jest.fn(),
  openPhoneSettings: jest.fn(),
  pushProblem: jest.fn(),
  systemLimit: jest.fn(),
}));

let phone: NotifyPhone;
let appIs: (state: string) => void;
let connectionIs: (connection: SyncState["connection"]) => void;
let conns: Record<string, SourceConn>;

function Probe() {
  useOwedNotifySettings(conns, phone.store);
  return <Text>ready</Text>;
}
const settle = () => act(async () => void (await new Promise((done) => setImmediate(() => done(undefined)))));

beforeEach(async () => {
  phone = aNotifyPhone();
  const app = new Set<(s: string) => void>();
  appIs = (s) => app.forEach((f) => f(s));
  jest.spyOn(AppState, "addEventListener").mockImplementation((_type, f) => {
    app.add(f as (s: string) => void);
    return { remove: () => app.delete(f as (s: string) => void) } as unknown as ReturnType<typeof AppState.addEventListener>;
  });
  const hearing = new Set<(s: { connection: string }) => void>();
  connectionIs = (connection) => hearing.forEach((f) => f({ connection }));
  const sync = {
    getState: () => ({ connection: "offline" }),
    subscribe: (f: (s: { connection: string }) => void) => (hearing.add(f), () => hearing.delete(f)),
  };
  conns = { home: { source: { id: "home" }, signedIn: true, client: phone.home.client, sync } as unknown as SourceConn };
  await phone.store.setDevice("home", { deviceId: "d1", route: "relay" });
  phone.home.at.settings.quiet.on = true;
  await readNotifySettings(phone.store, "home", phone.home.client);
  phone.home.at.down = true;
});
afterEach(() => {
  jest.restoreAllMocks();
  phone.home.at.settings.quiet.on = false;
});

/** Quiet hours were turned off here while the server was away, and the app was closed. */
const owed = () => oweNotifySettings(phone.store, "home", { quiet: { on: false } });

it.each([
  ["the server answers again", () => connectionIs("polling")],
  ["the app comes back", () => appIs("active")],
  ["the app starts", async () => void (await screen.unmount(), await render(<Probe />))],
])("sends what a server was away for once %s, one time", async (_, when) => {
  await owed();
  await render(<Probe />);
  await settle();
  expect(phone.home.at.settings.quiet.on).toBe(true);
  phone.home.at.down = false;
  await act(async () => when());
  await settle();
  expect(phone.home.at.settings.quiet.on).toBe(false);
  // Changed elsewhere since: that is nobody's to undo.
  phone.home.at.settings.quiet = { ...phone.home.at.settings.quiet, on: true };
  await act(async () => (connectionIs("offline"), connectionIs("live"), appIs("active")));
  await settle();
  expect(phone.home.at.settings.quiet.on).toBe(true);
  expect(changesSent(phone.home.call)).toEqual(["notification-settings-change"]);
});

it("leaves a server alone that somebody changed meanwhile, or whose notifications are off here now", async () => {
  await owed();
  phone.home.at.down = false;
  phone.home.at.settings.quiet = { ...phone.home.at.settings.quiet, start: "20:00" };
  await render(<Probe />);
  await settle();
  expect(phone.home.at.settings.quiet).toMatchObject({ on: true, start: "20:00" });
  await owed();
  await phone.store.clearDevice("home");
  await act(async () => appIs("active"));
  await settle();
  expect(changesSent(phone.home.call)).toEqual([]);
  expect((await phone.store.notifySettings("home")).owed).toBeUndefined();
});

it("asks a server nothing it owes nothing", async () => {
  phone.home.at.down = false;
  phone.home.call.mockClear();
  await render(<Probe />);
  await act(async () => (connectionIs("live"), appIs("active")));
  await settle();
  expect(phone.home.call).not.toHaveBeenCalled();
});
