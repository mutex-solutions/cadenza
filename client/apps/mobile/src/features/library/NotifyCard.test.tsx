// The card in the library with the hook that keeps it: only the phone's notification module and the servers are fakes.
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { AppState } from "react-native";
import { ApiError, PlainError, type Client } from "@cadenza/app-transport";
import { ShellContext, useShell, type Shell } from "../../app/shell";
import { useNotifyAsk } from "../../app/useNotifyAsk";
import type { Sources } from "../../app/useSources";
import { NotAllowed } from "../../lib/notifyAsk";
import type { DeviceRegistrations } from "../../lib/pushRegistration";
import { createSourceStore, type SourceStore } from "../../lib/sourceStore";
import {
  canNotify,
  enableNotifications,
  ensureNotifications,
  openPhoneSettings,
  pushProblem,
  systemLimit,
} from "../../native/notifications";
import { screenReaderProblems } from "../../test/a11y";
import { SafeArea } from "../../test/safeArea";
import { aSource } from "../../test/shellSources";
import { fakeLibrary, shellWith, sourceLib, yourItem } from "../../test/library";
import { LibraryScreen } from "./LibraryScreen";
import { NotifyCard } from "./NotifyCard";

jest.mock("../../native/notifications", () => ({
  canNotify: jest.fn(),
  enableNotifications: jest.fn(),
  ensureNotifications: jest.fn(),
  openPhoneSettings: jest.fn(),
  pushProblem: jest.fn(),
  systemLimit: jest.fn(),
}));

const ASK = "Get a notification when an agent needs you";
const HOME = aSource("http://cz.local", "Home");
const WORK = aSource("https://work.example", "Work");
const REFUSED = "Blocked by iOS";

let allowed: boolean;
let store: SourceStore;
let toast: jest.Mock<(text: string) => void>;
let listeners: Set<(state: string) => void>;
const comeBack = () => act(async () => [...listeners].forEach((f) => f("active")));

beforeEach(() => {
  const kept = new Map<string, string>();
  store = createSourceStore({
    getItemAsync: async (k) => kept.get(k) ?? null,
    setItemAsync: async (k, v) => void kept.set(k, v),
    deleteItemAsync: async (k) => void kept.delete(k),
  });
  toast = jest.fn();
  allowed = false;
  jest.mocked(systemLimit).mockImplementation(async () => (allowed ? null : { blocked: true, why: REFUSED }));
  jest.mocked(canNotify).mockReset().mockResolvedValue(true);
  jest.mocked(ensureNotifications).mockReset().mockResolvedValue(undefined);
  jest.mocked(pushProblem).mockReset().mockResolvedValue(null);
  jest.mocked(openPhoneSettings).mockReset().mockResolvedValue(undefined);
  jest
    .mocked(enableNotifications)
    .mockReset()
    .mockImplementation(async (_c: Client, devices: DeviceRegistrations) => {
      allowed = true;
      await devices.set({ deviceId: "d1" });
    });
  listeners = new Set();
  jest.spyOn(AppState, "addEventListener").mockImplementation((_type, f) => {
    const listener = f as (state: string) => void;
    listeners.add(listener);
    return { remove: () => listeners.delete(listener) } as unknown as ReturnType<typeof AppState.addEventListener>;
  });
});

const sourcesOf = (list: (typeof HOME)[], signedIn = list) =>
  ({
    list,
    conns: Object.fromEntries(list.map((s) => [s.id, { source: s, signedIn: signedIn.includes(s), client: { of: s.id } }])),
  }) as unknown as Sources;

function Library({ sources, away }: { sources: Sources; away?: boolean }) {
  const notify = useNotifyAsk(sources, store, toast);
  return (
    <SafeArea>
      <ShellContext.Provider value={{ notify } as unknown as Shell}>{away ? null : <NotifyCard />}</ShellContext.Provider>
    </SafeArea>
  );
}

const show = (sources: Sources) => render(<Library sources={sources} />);
/** The app started again: nothing is left but what the phone keeps. */
const restart = async (sources: Sources) => {
  await screen.unmount();
  await show(sources);
};

describe("the card about notifications", () => {
  it("asks who never decided, and touches no system dialog before Turn on", async () => {
    await show(sourcesOf([HOME]));
    expect(await screen.findByText(ASK)).toBeTruthy();
    expect(enableNotifications).not.toHaveBeenCalled();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByTestId("notify-on"));
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Notifications are on."));
    expect(enableNotifications).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId("notify-card")).toBeNull();
    expect(await store.getDevice(HOME.id)).toEqual({ deviceId: "d1" });
  });

  it("names the server asking when its namesake is signed out", async () => {
    await show(sourcesOf([HOME, WORK, aSource("https://other.test", "Home")], [HOME, WORK]));
    expect(await screen.findByText("From Home (cz.local), on this phone.")).toBeTruthy();
  });

  it("asks right after the first sign-in", async () => {
    const { rerender } = await show(sourcesOf([HOME], []));
    expect(screen.queryByTestId("notify-card")).toBeNull();
    await rerender(<Library sources={sourcesOf([HOME])} />);
    expect(await screen.findByText(ASK)).toBeTruthy();
  });

  it("keeps Not now for good", async () => {
    const sources = sourcesOf([HOME]);
    await show(sources);
    await fireEvent.press(await screen.findByTestId("notify-later"));
    expect(screen.queryByTestId("notify-card")).toBeNull();
    await comeBack();
    await restart(sources);
    expect(screen.queryByTestId("notify-card")).toBeNull();
    expect(enableNotifications).not.toHaveBeenCalled();
  });

  it("asks nobody who turned them off, nor where the server can't send", async () => {
    await store.setDevice(HOME.id, { deviceId: "d1" });
    await store.clearDevice(HOME.id);
    jest.mocked(canNotify).mockResolvedValue(false);
    await show(sourcesOf([HOME, WORK]));
    expect(canNotify).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId("notify-card")).toBeNull();
  });

  it("shows one card with several sources, and the next only when the app comes back", async () => {
    await show(sourcesOf([HOME, WORK]));
    expect(await screen.findByText("From Home, on this phone.")).toBeTruthy();
    expect(screen.getAllByTestId("notify-card")).toHaveLength(1);
    await fireEvent.press(screen.getByTestId("notify-on"));
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Notifications are on for Home."));
    expect(screen.queryByTestId("notify-card")).toBeNull();
    await comeBack();
    expect(await screen.findByText("From Work, on this phone.")).toBeTruthy();
  });

  it("says why it didn't work, and can be tried again", async () => {
    jest.mocked(enableNotifications).mockRejectedValueOnce(new PlainError("Can't reach the server"));
    await show(sourcesOf([HOME]));
    await fireEvent.press(await screen.findByTestId("notify-on"));
    expect(await screen.findByText("Can't reach the server.")).toBeTruthy();
    expect(screen.queryByTestId("notify-settings")).toBeNull();
    await fireEvent.press(screen.getByTestId("notify-on"));
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Notifications are on."));
  });

  it("leads to the phone's settings after a refusal, and finishes when they were allowed there", async () => {
    jest.mocked(enableNotifications).mockRejectedValueOnce(new NotAllowed(REFUSED));
    await show(sourcesOf([HOME]));
    await fireEvent.press(await screen.findByTestId("notify-on"));
    expect(await screen.findByText(`${REFUSED}.`)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("notify-settings"));
    expect(openPhoneSettings).toHaveBeenCalledTimes(1);
    await comeBack();
    expect(screen.getByText(`${REFUSED}.`)).toBeTruthy();
    expect(enableNotifications).toHaveBeenCalledTimes(1);
    allowed = true;
    await comeBack();
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Notifications are on."));
    expect(screen.queryByTestId("notify-card")).toBeNull();
  });

  it("says once that the system took the permission away, and again only after it was given back", async () => {
    await store.setDevice(HOME.id, { deviceId: "d1" });
    const sources = sourcesOf([HOME]);
    await show(sources);
    expect(await screen.findByText(REFUSED)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Settings, Notifications, Blocked by iOS" }));
    expect(openPhoneSettings).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId("notify-card")).toBeNull();
    await comeBack();
    await restart(sources);
    expect(screen.queryByTestId("notify-card")).toBeNull();
    allowed = true;
    await comeBack();
    allowed = false;
    await comeBack();
    expect(await screen.findByText(REFUSED)).toBeTruthy();
  });

  it("asks nothing where they were on before a sign-out: they come back by themselves", async () => {
    allowed = true;
    await store.setDevice(HOME.id, { deviceId: "d1" });
    await store.signOut(HOME.id);
    await show(sourcesOf([HOME, WORK]));
    expect(await screen.findByText("From Work, on this phone.")).toBeTruthy();
    expect(canNotify).toHaveBeenCalledTimes(1);
  });

  it("says why they broke, with the one thing that mends it, and that it worked", async () => {
    allowed = true;
    await store.setDevice(HOME.id, { deviceId: "d1" });
    await store.signOut(HOME.id);
    jest.mocked(ensureNotifications).mockRejectedValue(new ApiError("conflict", "no", 409));
    await show(sourcesOf([HOME, WORK]));
    await fireEvent.press(await screen.findByRole("button", { name: "Reconnect, Notifications, Home · Disconnected" }));
    expect(await screen.findByText("Home · Reconnected")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("leaves a server out of reach to the library's own words", async () => {
    allowed = true;
    await store.setDevice(HOME.id, { deviceId: "d1" });
    await store.signOut(HOME.id);
    jest.mocked(ensureNotifications).mockRejectedValue(new ApiError("offline", "Can't reach the server", 0));
    await show(sourcesOf([HOME]));
    await waitFor(() => expect(ensureNotifications).toHaveBeenCalled());
    expect(screen.queryByTestId("notify-card")).toBeNull();
  });

  it("says nothing while Allow notifications is off, also for a new source", async () => {
    await store.setNotificationsOff(true);
    await show(sourcesOf([HOME, WORK]));
    await comeBack();
    expect(screen.queryByTestId("notify-card")).toBeNull();
    expect(canNotify).not.toHaveBeenCalled();
  });

  it("goes when they were turned on in Settings meanwhile", async () => {
    const sources = sourcesOf([HOME]);
    const { rerender } = await show(sources);
    expect(await screen.findByText(ASK)).toBeTruthy();
    await rerender(<Library sources={sources} away />);
    allowed = true;
    await store.setDevice(HOME.id, { deviceId: "d1" });
    await rerender(<Library sources={sources} />);
    await waitFor(() => expect(screen.queryByTestId("notify-card")).toBeNull());
  });
});

it("stands over the library's rows, not in the sidebar", async () => {
  const { Wrapper } = shellWith(fakeLibrary({ libs: [sourceLib("home", [yourItem("t_1")])] }));
  const none = () => undefined;
  const notify = { card: { kind: "ask" as const, source: "home" }, look: none, turnOn: none, notNow: none, openSettings: none };
  function Asked({ sidebar }: { sidebar?: boolean }) {
    const shell = useShell();
    const menu = { copyLink: none, access: none, share: none };
    return (
      <ShellContext.Provider value={{ ...shell, notify }}>
        <LibraryScreen sidebar={sidebar} onOpen={none} onOpenLink={none} onSignIn={none} menu={menu} />
      </ShellContext.Provider>
    );
  }
  const { rerender } = await render(<Asked />, { wrapper: Wrapper });
  expect(await screen.findByTestId("notify-card")).toBeTruthy();
  await rerender(<Asked sidebar />);
  expect(screen.queryByTestId("notify-card")).toBeNull();
});
