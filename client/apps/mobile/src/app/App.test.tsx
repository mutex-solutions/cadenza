// The whole app around its screens: the library is a stand-in, the screen under test is the real one.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { AppState, BackHandler, StyleSheet, type ViewStyle } from "react-native";
import { askLeaving, readVersion } from "@cadenza/app-state";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { renderTrace } from "../test/renderTrace";
import App from "../../App";
import { fakeClient, fakeSync } from "../test/artifact";
import { unsent } from "../lib/unsent";
import { disablePushRegistration } from "../lib/pushRegistration";
import { devicesOf } from "../lib/sourceStore";
import { sourceStore } from "../native/sourceStore";
import type { Shell } from "./shell";
import type { IncomingHandlers } from "./useIncoming";

const mockShell: { nav?: Shell["nav"]; notify?: Shell["notify"] } = {};
const mockNotify = { can: false };
const mockIncoming: { handlers?: Pick<IncomingHandlers, "onNotification"> } = {};
const mockHooks: {
  on?: { waits(id: string): Promise<boolean>; kept(name: string, id: string): void; removed(id: string, elsewhere?: string): void };
} = {};
const mockSettings: { at?: number } = {};
const mockBroken = { settings: false, home: false };
const mockSources = {
  list: [{ id: "home", name: "Home", url: "https://home.test", addedAt: 0 }],
  conns: {
    home: {
      source: { id: "home", name: "Home", url: "https://home.test" },
      signedIn: true,
      client: fakeClient({ access: () => ({ level: 2, new_readers: 0 }) }),
      sync: fakeSync(),
    },
  },
  modes: {},
  library: { subscribe: () => () => undefined, getState: () => ({ libs: [], allLibs: [] }) },
};
jest.mock(
  "react-native-safe-area-context",
  () => jest.requireActual<{ default: object }>("react-native-safe-area-context/jest/mock").default,
);
jest.mock("../native/secureStore", () => ({
  secureStore: { getItemAsync: async () => null, setItemAsync: async () => undefined, deleteItemAsync: async () => undefined },
}));
jest.mock("../native/notifications", () => ({ systemLimit: async () => null, canNotify: async () => mockNotify.can }));
jest.mock("../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../native/photos", () => ({ pickPhotos: jest.fn(), pickMedia: jest.fn() }));
jest.mock("../features/settings/SettingsScreen", () => ({
  SettingsScreen: ({ at }: { at?: number }) => {
    if (mockBroken.settings) throw new Error("no list of people");
    mockSettings.at = at;
    return null;
  },
}));
jest.mock("../features/shared/SharedCopyScreen", () => ({ SharedCopyScreen: () => null }));
jest.mock("../features/sources/SignInScreen", () => ({ SignInScreen: () => null }));
jest.mock("../native/disk", () => ({ sourceDisk: () => undefined }));
jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../features/note/notes", () => jest.requireActual<typeof import("../test/noteMocks")>("../test/noteMocks").notesModule);
jest.mock("../native/licences", () => ({ licencesText: async () => "npm react@19.3.1" }));
jest.mock("../native/editorPage", () => ({ editorPage: async () => "" }));
jest.mock("../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("./useSources", () => ({
  useSources: (_store: unknown, _diskOf: unknown, on: typeof mockHooks.on) => {
    mockHooks.on = on;
    return mockSources;
  },
}));
jest.mock("./useInstallCheck", () => ({ useInstallCheck: () => true }));
jest.mock("./useIncoming", () => ({
  useIncoming: (_ready: unknown, handlers: Pick<IncomingHandlers, "onNotification">) => {
    mockIncoming.handlers = handlers;
  },
}));
jest.mock("./useSettingsSync", () => ({ useSettingsSync: () => undefined }));
jest.mock("./useForgetPeople", () => ({ useForgetPeople: () => undefined }));
jest.mock("./useWelcomeChoice", () => ({ useWelcomeChoice: () => [false, () => undefined] }));
jest.mock("./useLinkOpener", () => ({ useLinkOpener: () => ({ open: () => undefined }) }));
jest.mock("./Home", () => ({
  Home: () => {
    Object.assign(mockShell, jest.requireActual<typeof import("./shell")>("./shell").useShell());
    if (mockBroken.home) throw new Error("no title");
    return jest.requireActual<typeof import("react")>("react").createElement("Home", { testID: "home" });
  },
}));

type Shown = ReturnType<typeof screen.getByRole>;

/** What is drawn after a button, over the screen it is in, and could take its taps. */
function over(button: Shown): unknown[] {
  const found: unknown[] = [];
  for (let at: Shown = button; at.parent; at = at.parent) {
    const beside = at.parent.children;
    for (const next of beside.slice(beside.indexOf(at) + 1)) {
      if (typeof next === "string" || next.props.pointerEvents === "none") continue;
      if (StyleSheet.flatten(next.props.style as ViewStyle)?.position === "absolute") found.push(next.props.style);
    }
  }
  return found;
}

it("opens the shell once and stays quiet when it returns to the foreground", async () => {
  jest.mocked(AppState.addEventListener).mockClear();
  const trace = renderTrace("App", () => mockSources.conns.home.client.call.mock.calls.map(([name]) => name));
  await render(trace.wrap(<App />));
  expect(screen.getByTestId("home")).toBeTruthy();
  trace.step("cold shell", 2);
  for (const state of ["background", "active"]) {
    const changes = jest.mocked(AppState.addEventListener).mock.calls.filter(([kind]) => kind === "change");
    expect(changes.length).toBeGreaterThan(0);
    await act(async () => changes.forEach(([, f]) => (f as (s: string) => void)(state)));
    trace.step(state, 0);
  }
});

it("gives the library the question about notifications", async () => {
  mockNotify.can = true;
  await render(<App />);
  await act(async () => undefined);
  expect(mockShell.notify?.card).toEqual({ kind: "ask", source: "home" });
  mockNotify.can = false;
});

it("has nothing lying over the canvas's Heading button, and can be swiped back", async () => {
  await render(<App />);
  await act(async () => mockShell.nav?.({ type: "push", screen: { name: "canvas", source: "home" } }));
  expect(over(screen.getByRole("button", { name: "Heading" }))).toEqual([]);
  expect(screen.getByTestId("swipe-back").props.onMoveShouldSetResponderCapture).toBeInstanceOf(Function);
});

it("leads back to the library from the Settings a notification opened", async () => {
  await render(<App />);
  await act(async () => mockIncoming.handlers?.onNotification({ settings: true }));
  expect(screen.queryByTestId("home")).toBeNull();
  await act(async () => mockShell.nav?.({ type: "pop" }));
  expect(screen.getByTestId("home")).toBeTruthy();
});

it("leaves a screen with words that are nowhere else only once it lets go, by Back as by a notification", async () => {
  type OnBack = Parameters<typeof BackHandler.addEventListener>[1];
  const backs: OnBack[] = [];
  const spy = jest.spyOn(BackHandler, "addEventListener").mockImplementation((_, f) => {
    backs.push(f);
    return { remove: () => void backs.splice(backs.indexOf(f), 1) };
  });
  await render(<App />);
  await act(async () => mockShell.nav?.({ type: "push", screen: { name: "licences" } }));
  let answer = (_: boolean) => {};
  const stop = askLeaving(() => new Promise((done) => (answer = done)));
  const licences = () => screen.queryByRole("header", { name: "Open-source licences" });
  await act(async () => void backs.at(-1)?.({} as Parameters<OnBack>[0]));
  expect(licences()).toBeTruthy();
  await act(async () => answer(false));
  expect(licences()).toBeTruthy();
  await act(async () => mockShell.nav?.({ type: "open", source: "home", id: "t1" }));
  expect(licences()).toBeTruthy();
  await act(async () => answer(true));
  expect(licences()).toBeNull();
  stop();
  spy.mockRestore();
});

it("opens nothing for a request for a key where the source doesn't offer keys", async () => {
  await render(<App />);
  await act(async () => mockIncoming.handlers?.onNotification({ key: "kr_1", origin: "https://home.test" }));
  expect(mockSources.conns.home.client.call).toHaveBeenCalledWith("version");
  expect(screen.getByTestId("home")).toBeTruthy();
  expect(screen.queryByTestId("agent-keys")).toBeNull();
});

it("ignores a key notification after signing out even if the server still offers keys", async () => {
  const home = mockSources.conns.home;
  const previous = home.client;
  home.client = fakeClient({ version: () => ({ features: ["agent-keys-v2"] }) });
  home.signedIn = false;
  try {
    await render(<App />);
    await act(async () => mockIncoming.handlers?.onNotification({ key: "kr_1", origin: home.source.url }));
    expect(screen.queryByTestId("agent-keys") !== null).toBe(false);
    expect(screen.getByTestId("home")).toBeTruthy();
  } finally {
    home.client = previous;
    home.signedIn = true;
  }
});

it("asks a source nothing about a key once its person has signed out of it", async () => {
  const before = mockSources.conns.home;
  const client = fakeClient({ version: () => ({ features: ["agent-keys-v2"] }) });
  try {
    mockSources.conns.home = { ...before, signedIn: false, client };
    await render(<App />);
    jest.mocked(client.call).mockClear();
    await act(async () => mockIncoming.handlers?.onNotification({ key: "kr_1", origin: before.source.url }));
    expect(client.call).not.toHaveBeenCalledWith("version");
    expect(screen.queryByTestId("agent-keys")).toBeNull();
  } finally {
    mockSources.conns.home = before;
  }
});

it.each<[string, { signedIn: boolean }]>([
  ["signs out", { signedIn: false }],
  ["signs in again, maybe as somebody else,", { signedIn: true }],
])("opens no key screen when the person %s while the source is asked", async (_what, now) => {
  const before = mockSources.conns.home;
  let answer: (v: unknown) => void = () => undefined;
  const yes = { features: ["agent-keys-v2"] };
  try {
    mockSources.conns.home = { ...before, client: fakeClient({ version: () => new Promise((done) => (answer = done)) }) };
    await render(<App />);
    await act(async () => mockIncoming.handlers?.onNotification({ key: "kr_1", origin: before.source.url }));
    mockSources.conns.home = { ...before, ...now, client: fakeClient({ version: () => yes }) };
    await act(async () => mockHooks.on?.kept?.("Home", "home"));
    // Even a screen that immediately closes would still unmount the library.
    const home = screen.getByTestId("home");
    await act(async () => answer(yes));
    expect(screen.queryByTestId("agent-keys")).toBeNull();
    expect(screen.getByTestId("home") === home).toBe(true);
  } finally {
    mockSources.conns.home = before;
  }
});

it("keeps the library mounted when a newer read withdraws keys while a tap waits", async () => {
  const before = mockSources.conns.home;
  let release!: () => void;
  const late = new Promise<void>((done) => (release = done));
  let first = true;
  const client = fakeClient({
    version: async () => {
      if (!first) return { features: [] };
      first = false;
      await late;
      return { features: ["agent-keys-v2"] };
    },
  });
  try {
    mockSources.conns.home = { ...before, client };
    await render(<App />);
    expect(first).toBe(true);
    const home = screen.getByTestId("home");
    await act(async () => mockIncoming.handlers?.onNotification({ key: "kr_1", origin: before.source.url }));
    expect(first).toBe(false);
    await act(async () => {
      await readVersion(client);
      release();
    });
    expect(screen.queryByTestId("agent-keys")).toBeNull();
    expect(screen.getByTestId("home") === home).toBe(true);
  } finally {
    mockSources.conns.home = before;
  }
});

it("ignores a key tap if the sign-in changed while finding its relay source", async () => {
  const before = mockSources.conns.home;
  let finish!: () => void;
  const read = new Promise<void>((done) => (finish = done));
  const saved = jest.spyOn(sourceStore, "getDevice").mockImplementationOnce(async () => {
    await read;
    return { deviceId: "d", relayServer: "relay" };
  });
  try {
    await render(<App />);
    await act(async () => mockIncoming.handlers?.onNotification({ key: "kr_1", server: "relay" }));
    expect(saved).toHaveBeenCalledWith("home");
    mockSources.conns.home = { ...before, client: fakeClient({ version: () => ({ features: ["agent-keys-v2"] }) }) };
    await act(async () => mockHooks.on?.kept?.("Home", "home"));
    jest.mocked(before.client.call).mockClear();
    await act(async () => finish());
    expect(screen.queryAllByTestId("agent-keys")).toHaveLength(0);
    // Nor is the source asked for a sign-in that is over.
    expect(before.client.call).not.toHaveBeenCalledWith("version");
  } finally {
    saved.mockRestore();
    mockSources.conns.home = before;
  }
});

it("adds the relay's id after a tap only once an earlier client of the source is done with the registration", async () => {
  const before = mockSources.conns.home;
  const relay = "s".repeat(43);
  const saved = jest.spyOn(sourceStore, "getDevice").mockImplementation(async () => ({ deviceId: "d", route: "relay" }));
  const written = jest.spyOn(sourceStore, "setDevice").mockImplementation(async () => undefined);
  let finish!: () => void;
  const busy = new Promise<null>((done) => (finish = () => done(null)));
  try {
    const earlier = disablePushRegistration({ client: before.client, devices: { ...devicesOf(sourceStore, "home"), get: () => busy } });
    mockSources.conns.home = { ...before, client: fakeClient({ "push-config": () => ({ providers: ["relay"], relay_server: relay }) }) };
    await render(<App />);
    await act(async () => mockIncoming.handlers?.onNotification({ server: relay }));
    expect(mockSources.conns.home.client.call).toHaveBeenCalledWith("push-config");
    expect(written).not.toHaveBeenCalled();
    await act(async () => {
      finish();
      await earlier;
    });
    expect(written).toHaveBeenCalledWith("home", { deviceId: "d", route: "relay", relayServer: relay });
  } finally {
    saved.mockRestore();
    written.mockRestore();
    mockSources.conns.home = before;
  }
});

it("closes an open key screen when the person signs out, though the server still says yes", async () => {
  const before = mockSources.conns.home;
  try {
    mockSources.conns.home = { ...before, client: fakeClient({ version: () => ({ features: ["agent-keys-v2"] }) }) };
    await render(<App />);
    await act(async () =>
      mockShell.nav?.({ type: "push", screen: { name: "agent-keys", source: "home", client: mockSources.conns.home.client } }),
    );
    expect(await screen.findByTestId("agent-keys")).toBeTruthy();
    mockSources.conns.home = { ...mockSources.conns.home, signedIn: false };
    await act(async () => mockHooks.on?.kept?.("Home", "home"));
    expect(screen.queryByTestId("agent-keys")).toBeNull();
    expect(screen.getByTestId("home")).toBeTruthy();
  } finally {
    mockSources.conns.home = before;
  }
});

it("closes an open key request when another sign-in replaces the first one", async () => {
  const before = mockSources.conns.home;
  const signedIn = () => ({ ...before, client: fakeClient({ version: () => ({ features: ["agent-keys-v2"] }) }) });
  try {
    mockSources.conns.home = signedIn();
    await render(<App />);
    await act(async () => mockIncoming.handlers?.onNotification({ key: "kr_1", origin: before.source.url }));
    await act(async () => mockIncoming.handlers?.onNotification({ key: "kr_1", origin: before.source.url }));
    expect(screen.getByTestId("agent-keys")).toBeTruthy();
    // The one the notification is about.
    expect(mockSources.conns.home.client.call).toHaveBeenCalledWith("key-request", expect.objectContaining({ params: { id: "kr_1" } }));
    mockSources.conns.home = signedIn();
    await act(async () => mockHooks.on?.kept?.("Home", "home"));
    expect(screen.queryAllByTestId("agent-keys")).toHaveLength(0);
    expect(screen.getByTestId("home")).toBeTruthy();
  } finally {
    mockSources.conns.home = before;
  }
});

it("closes a mounted key screen when the same source no longer offers keys on tap", async () => {
  const home = mockSources.conns.home;
  const previous = home.client;
  let features = ["agent-keys-v2"];
  home.client = fakeClient({ version: () => ({ features }) });
  const tap = () => mockIncoming.handlers?.onNotification({ key: "kr_1", origin: home.source.url });
  try {
    await render(<App />);
    await act(async () => tap());
    expect(screen.getByTestId("agent-keys")).toBeTruthy();
    features = [];
    await act(async () => tap());
    expect(screen.queryAllByTestId("agent-keys").length).toBe(0);
  } finally {
    home.client = previous;
  }
});

it("opens the open-source licences, and Back leaves them", async () => {
  await render(<App />);
  await act(async () => mockShell.nav?.({ type: "push", screen: { name: "licences" } }));
  expect(screen.getByRole("header", { name: "Open-source licences" })).toBeTruthy();
  expect(await screen.findByText("npm react@19.3.1")).toBeTruthy();
  await fireEvent.press(screen.getByRole("button", { name: "Back" }));
  expect(screen.getByTestId("home")).toBeTruthy();
});

it("comes back from the licences to the place in Settings", async () => {
  await render(<App />);
  await act(async () => {
    mockShell.nav?.({ type: "push", screen: { name: "settings" } });
    mockShell.nav?.({ type: "replace", screen: { name: "settings", at: 610 } });
    mockShell.nav?.({ type: "push", screen: { name: "licences" } });
  });
  expect(mockSettings.at).toBeUndefined();
  await fireEvent.press(screen.getByRole("button", { name: "Back" }));
  expect(mockSettings.at).toBe(610);
});

it("leads from the @name after a sign-in to the library, by the phone's Back as by Not now", async () => {
  const people = { handle: "", people_field: "known", suggested: "mai.tran", suggested_from: "email", ask_handle: true } as PeopleSettings;
  type OnBack = Parameters<typeof BackHandler.addEventListener>[1];
  const backs: OnBack[] = [];
  const spy = jest.spyOn(BackHandler, "addEventListener").mockImplementation((_, f) => {
    backs.push(f);
    return { remove: () => void backs.splice(backs.indexOf(f), 1) };
  });
  await render(<App />);
  // The phone asks the newest listener first.
  for (const leave of [
    () => act(async () => void backs.at(-1)?.({} as Parameters<OnBack>[0])),
    () => fireEvent.press(screen.getByRole("button", { name: "Not now" })),
  ]) {
    await act(async () => mockShell.nav?.({ type: "offer", screen: { name: "your-name", source: "home", people, owner: false } }));
    expect(screen.getByRole("header", { name: "Your @name" })).toBeTruthy();
    expect(screen.queryByTestId("home")).toBeNull();
    await leave();
    expect(screen.getByTestId("home")).toBeTruthy();
  }
  spy.mockRestore();
});

it("says that a source removed elsewhere stays for what was not sent, and leads to it", async () => {
  await render(<App />);
  expect(await mockHooks.on?.waits("home")).toBe(false);
  unsent.keep("home", "q_1", { note: "Monday" });
  expect(await mockHooks.on?.waits("home")).toBe(true);
  await act(async () => mockHooks.on?.kept("Home", "home"));
  expect(screen.getByText("Home was removed on another device. It stays here until what you wrote is sent.")).toBeTruthy();
  await fireEvent.press(screen.getByRole("button", { name: "Open" }));
  expect(screen.getByRole("header", { name: "Home" })).toBeTruthy();
  await unsent.forget("home");
});

it("leads back to the library, not to an empty screen, when the source of the open canvas goes", async () => {
  const { home } = mockSources.conns;
  const { rerender } = await render(<App />);
  await act(async () => mockShell.nav?.({ type: "push", screen: { name: "canvas", source: "home" } }));
  expect(screen.queryByTestId("home")).toBeNull();
  try {
    Object.assign(mockSources, { conns: {} });
    await act(async () => mockHooks.on?.removed("home", "Home"));
    await rerender(<App />);
    expect(screen.queryByTestId("home")).toBeTruthy();
    expect(screen.getByText("Home was removed on another device, so it closed here too.")).toBeTruthy();
  } finally {
    Object.assign(mockSources, { conns: { home } });
  }
});

describe("a screen that fails to draw", () => {
  beforeEach(() => {
    jest.spyOn(console, "error").mockImplementation(() => undefined);
    jest.spyOn(console, "warn").mockImplementation(() => undefined);
  });
  afterEach(() => {
    Object.assign(mockBroken, { settings: false, home: false });
    jest.restoreAllMocks();
  });
  const openSettings = () => act(async () => mockShell.nav?.({ type: "push", screen: { name: "settings" } }));

  it("has Back, which leads to the screen before", async () => {
    mockBroken.settings = true;
    await render(<App />);
    await openSettings();
    expect(screen.getByText("Something went wrong")).toBeTruthy();
    expect(screen.queryByTestId("home")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(screen.queryByText("Something went wrong")).toBeNull();
    expect(screen.getByTestId("home")).toBeTruthy();
  });

  it("has Back to the library when a notification opened it", async () => {
    mockBroken.settings = true;
    await render(<App />);
    await act(async () => mockIncoming.handlers?.onNotification({ settings: true }));
    expect(screen.getByText("Something went wrong")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(screen.getByTestId("home")).toBeTruthy();
  });

  it("asks the source for an artifact again before Try again draws it", async () => {
    mockBroken.home = true;
    const { sync } = mockSources.conns.home;
    sync.refreshThread.mockImplementationOnce(async () => void (mockBroken.home = false));
    await render(<App />);
    await act(async () => mockShell.nav?.({ type: "open", source: "home", id: "t1" }));
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(sync.refreshThread).toHaveBeenCalledWith("t1");
    expect(screen.getByTestId("home")).toBeTruthy();
  });

  it("draws what is saved once more when the source is out of reach", async () => {
    mockBroken.home = true;
    const { sync } = mockSources.conns.home;
    sync.refreshThread.mockRejectedValueOnce(new Error("Can't reach the server"));
    await render(<App />);
    await act(async () => mockShell.nav?.({ type: "open", source: "home", id: "t1" }));
    mockBroken.home = false;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(screen.getByTestId("home")).toBeTruthy();
  });

  it("can be tried again while the one before is still loading", async () => {
    Object.assign(mockBroken, { home: true, settings: true });
    mockSources.conns.home.sync.refreshThread.mockReturnValueOnce(new Promise(() => undefined));
    await render(<App />);
    await act(async () => mockShell.nav?.({ type: "open", source: "home", id: "t1" }));
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    await openSettings();
    mockBroken.settings = false;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(screen.queryByText("Something went wrong")).toBeNull();
  });

  it("gives way to what a notification or link opens", async () => {
    mockBroken.settings = true;
    await render(<App />);
    await openSettings();
    await act(async () => mockShell.nav?.({ type: "open", source: "home", id: "t1" }));
    expect(screen.queryByText("Something went wrong")).toBeNull();
    expect(screen.getByTestId("home")).toBeTruthy();
  });

  it("has only Try again on the first screen", async () => {
    mockBroken.home = true;
    await render(<App />);
    expect(screen.queryByRole("button", { name: "Back" })).toBeNull();
    mockBroken.home = false;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(screen.getByTestId("home")).toBeTruthy();
  });
});
