// The whole app with a server behind it: what a person wants from Settings, pressed from the library, and in how many presses.
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { Dimensions } from "react-native";
import type { Source } from "@cadenza/app-state";
import App from "../../App";
import { fakeSync } from "../test/artifact";
import { screenReaderProblems } from "../test/a11y";
import { noteMocks } from "../test/noteMocks";
import { serverOf } from "../test/source";
import { ApiError } from "@cadenza/app-transport";

type Mocks = typeof import("../test/noteMocks");
const mockLeft = { signOut: jest.fn(async (_id: string) => undefined), remove: jest.fn(async (_id: string) => undefined) };
const mockWorld: { list: Source[]; conns: Record<string, unknown> } = { list: [], conns: {} };
jest.mock(
  "react-native-safe-area-context",
  () => jest.requireActual<{ default: object }>("react-native-safe-area-context/jest/mock").default,
);
jest.mock("../native/secureStore", () => jest.requireActual<Mocks>("../test/noteMocks").secureStoreModule);
jest.mock("../features/note/notes", () => jest.requireActual<Mocks>("../test/noteMocks").notesModule);
jest.mock("../native/notifications", () => ({ systemLimit: async () => null, canNotify: async () => false }));
jest.mock("../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../native/photos", () => ({ pickPhotos: jest.fn(), pickMedia: jest.fn() }));
jest.mock("../native/disk", () => ({ sourceDisk: () => undefined }));
jest.mock("../native/badge", () => ({ setAppBadge: () => undefined }));
jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../native/licences", () => ({ licencesText: async () => "npm react@19.3.1" }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.3.16", nativeBuildVersion: "1000032" }));
jest.mock("../features/library/LibraryScreen", () => ({ LibraryScreen: () => null }));
jest.mock("../features/sources/SignInScreen", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { SignInScreen: () => <Text testID="sign-in">Sign in</Text> };
});
// Notifications has its own tests; here is only the way there.
jest.mock("../features/settings/notifications/NotificationsScreen", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { NotificationsScreen: () => <Text testID="notifications-page">Notifications</Text> };
});
jest.mock("./useSources", () => ({
  useSources: () => ({
    ...mockWorld,
    ...mockLeft,
    modes: { homelab: "Local", work: "Public" },
    library: { subscribe: () => () => undefined, getState: () => mockLibrary },
    rename: async () => undefined,
  }),
}));
const mockLibrary = { libs: [], allLibs: [] };
jest.mock("./useInstallCheck", () => ({ useInstallCheck: () => true }));
jest.mock("./useIncoming", () => ({ useIncoming: () => undefined }));
jest.mock("./useSettingsSync", () => ({ useSettingsSync: () => undefined }));
jest.mock("./useForgetPeople", () => ({ useForgetPeople: () => undefined }));
jest.mock("./useWelcomeChoice", () => ({ useWelcomeChoice: () => [false, () => undefined] }));
jest.mock("./useLinkOpener", () => ({ useLinkOpener: () => ({ open: () => undefined }) }));

const NOW = Date.now();
const homelab: Source = { id: "homelab", name: "homelab", url: "http://192.168.1.5:20123", addedAt: 0 };
const work: Source = { id: "work", name: "Work", url: "https://cadenza.work.example", addedAt: 0 };
const ended: unknown[] = [];

/** How the servers are: as this app's own, out of reach, or v0.3.15 with what that one answers. */
type State = "now" | "offline" | "v0.3.15";
let state = "now" as State;
const V0315 = {
  version: {
    server: "0.3.15",
    api: 1,
    mode: "local",
    signin_methods: ["password"],
    legal: {},
    share_hosts: ["homelab"],
    push: { web: true, apps: true },
    features: ["questions", "editing", "pictures", "agent-publishing", "agent-archive", "one-setting", "notes", "send-once", "share"],
  },
  "agent-links": { copies: [] },
  "agent-publishing": { on: false, notice: false, hosts: [] },
  "trusted-device-requests": { requests: [] },
  "security-log": { entries: [] },
  retention: { archived_days: 0, grace_days: 7, agents_archive_others: false },
  people: { handle: "", name: "", who_can_send: "approve", contacts: [], blocked: [], sent_to: [] },
  devices: { devices: [] },
  notifications: { items: [] },
};

function server(mode: "local" | "public") {
  if (state === "offline") {
    const call = async () => {
      throw new ApiError("offline", "Can't reach the server", 0);
    };
    return { call } as unknown as ReturnType<typeof serverOf>["client"];
  }
  const laptop = { id: "d2", name: "Firefox · Linux" };
  const people = { handle: "mai", name: "Mai", people_field: "known", who_can_send: "approve", contacts: [], blocked: [], sent_to: [] };
  return serverOf({
    version: { mode, server: "0.3.16", share_hosts: true, signin_methods: ["passkey"], legal: {} },
    access: { level: 2, agents_edit: "own" },
    me: { owner_id: "o", role: mode === "public" ? "member" : "owner", email: "mai@example.com" },
    passkeys: { passkeys: [{ id: "k1", name: "Pixel 9", synced: true, created_at: NOW }] },
    "trusted-devices": {
      devices: [
        { id: "d1", name: "Pixel 9", last_seen_at: NOW },
        { ...laptop, last_seen_at: NOW },
      ],
    },
    "trusted-device-remove": (o: unknown) => void ended.push(o),
    "signin-devices": {
      devices: [
        { id: "d1", name: "Pixel 9", current: true, last_used_at: NOW },
        { ...laptop, last_used_at: NOW },
      ],
    },
    "signin-device-end": (o: unknown) => void ended.push(o),
    machines: { machines: [{ id: "m1", name: "laptop", created_at: 1, last_seen_at: NOW, sessions: 1 }] },
    sessions: { sessions: [{ id: "s1", machine_id: "m1", machine: "laptop", agent: "claude-code", created_at: NOW, last_used_at: 0 }] },
    mutes: { mutes: [{ id: "x1", scope: "machine", subject_id: "m1", created_at: 1 }] },
    grants: { grants: [] },
    retention: { archived_days: 0, agents_archive_others: false },
    pictures: { keep_sharp: false },
    "share-hosts": {
      hosts: [{ id: "h1", name: "Mutex", url: "https://mutex.test", agents_may_publish: false, copies: [], created_at: 0 }],
    },
    usage: { artifacts: 1, max_artifacts: 0, bytes: 1_288_490_189, max_bytes: 0 },
    "signin-settings": { owner_password: true, owner_password_only: true, home_password: false },
    people,
    "settings-mentions": { level: "view" },
    ...(state === "v0.3.15" ? V0315 : {}),
  }).client;
}

let presses = 0;
/** One press by a person, on what they see by this name. */
async function press(name: string | RegExp) {
  presses++;
  const found = [...screen.queryAllByRole("button", { name }), ...screen.queryAllByRole("tab", { name })];
  expect(found).toHaveLength(1);
  await fireEvent.press(found[0]!);
  await act(async () => undefined);
}
/** The app at its library, with these servers. */
async function library(...list: Source[]) {
  mockWorld.list = list;
  mockWorld.conns = Object.fromEntries(
    list.map((source) => [source.id, { source, signedIn: true, client: server(source === work ? "public" : "local"), sync: fakeSync() }]),
  );
  await render(<App />);
  await act(async () => undefined);
}

beforeEach(() => {
  state = "now";
  Dimensions.set({ window: { ...Dimensions.get("window"), width: 390, fontScale: 1 } });
  presses = 0;
  ended.length = 0;
  noteMocks.reset();
  jest.clearAllMocks();
});

type Look = { mode?: "light" | "dark"; fontScale?: number; width?: number; state?: State };
const MANY: [many: string, list: Source[]][] = [
  ["one server", [homelab]],
  ["two servers", [homelab, work]],
];
const LOOKS: [look: string, o: Look][] = [
  ["light", { mode: "light" }],
  ["dark", { mode: "dark" }],
  ["200 % text", { fontScale: 2 }],
  ["a closed Fold", { width: 344 }],
  ["an open Fold", { width: 700 }],
  ["no connection", { state: "offline" }],
  ["servers of v0.3.15", { state: "v0.3.15" }],
];
const WORLDS = MANY.flatMap(([many, list]) => LOOKS.map(([look, o]) => [`${many}, ${look}`, list, o] as const));

/** The app at its library, looking like this. */
async function begin(list: Source[], o: Look) {
  state = o.state ?? "now";
  Dimensions.set({ window: { ...Dimensions.get("window"), width: o.width ?? 390, fontScale: o.fontScale ?? 1 } });
  if (o.mode) noteMocks.flags.set("cadenza.appearance", o.mode);
  await library(...list);
}

describe.each(WORLDS)("this phone's settings from the library, with %s", (_many, list, o) => {
  const start = () => begin(list, o);

  it("finds quiet hours, the switch for all, and why nothing came: Notifications, two presses", async () => {
    await start();
    await press("More");
    await press(/^Notifications/);
    expect(screen.getByTestId("notifications-page")).toBeTruthy();
    expect(presses).toBe(2);
  });

  it("makes text bigger in four", async () => {
    await start();
    await press("More");
    await press("Settings");
    await press(/^Appearance/);
    await press("Large");
    expect(screen.getByRole("tab", { name: "Large", selected: true })).toBeTruthy();
    expect(presses).toBe(4);
  });

  it("goes dark in four, and Back says so", async () => {
    await start();
    await press("More");
    await press("Settings");
    await press(/^Appearance/);
    await press("Dark");
    expect(presses).toBe(4);
    await press("Back");
    expect(screen.getByRole("button", { name: "Appearance, Dark" })).toBeTruthy();
  });

  it("reads who may read new notes in two, and changes it in four", async () => {
    await start();
    await press("More");
    await press("Settings");
    await press("New notes, Only you");
    const away = o.state === "offline";
    const row = list.length > 1 ? "homelab" : "Agent access";
    await press(away ? row : `${row}, Same computer`);
    expect(screen.getByTestId("access-page")).toBeTruthy();
    expect(!!screen.queryByText("Can't reach the server.")).toBe(away);
    expect(presses).toBe(4);
    await press("Back");
    expect(screen.getByTestId("notes-page")).toBeTruthy();
  });

  it("reads the version in two", async () => {
    await start();
    await press("More");
    await press("Settings");
    expect(screen.getByLabelText("About, 0.3.16")).toBeTruthy();
    expect(presses).toBe(2);
  });
});

describe.each(WORLDS)("a server's settings from the library, with %s", (_many, list, o) => {
  const start = () => begin(list, o);

  it("removes an old laptop in six", async () => {
    await start();
    await press("More");
    await press("homelab");
    if (o.state === "offline") {
      await press("Devices");
      expect(screen.getByText("Can't reach the server.")).toBeTruthy();
      return;
    }
    await press("Devices, 3");
    await press(/^Firefox · Linux/);
    await press("Remove");
    expect(ended).toEqual([]);
    await press("Remove");
    expect(ended).toEqual([{ params: { id: "d2" } }]);
    expect(presses).toBe(6);
  });

  it.each([
    ["Sign out", "Sign out", mockLeft.signOut],
    ["Remove from this phone", "Remove", mockLeft.remove],
  ])("leaves in four: %s", async (row, yes, left) => {
    await start();
    await press("More");
    await press("homelab");
    await press(row);
    expect(left).not.toHaveBeenCalled();
    const button = screen.getAllByRole("button", { name: yes }).at(-1)!;
    presses++;
    await fireEvent.press(button);
    expect(left).toHaveBeenCalledWith("homelab");
    expect(presses).toBe(4);
  });

  it("adds a server in two", async () => {
    await start();
    await press("More");
    await press("Add server");
    expect(screen.getByTestId("sign-in")).toBeTruthy();
    expect(presses).toBe(2);
  });
});

/** The way to each page and each sheet from the library, and what stands there. */
const PLACES: [place: string, way: (string | RegExp)[], there: string][] = [
  ["menu", [], "library-menu"],
  ["first page", ["Settings"], "settings"],
  ["Appearance", ["Settings", /^Appearance/], "appearance-page"],
  ["Colours", ["Settings", /^Appearance/, /^Colours/], "pick-sheet"],
  ["New notes", ["Settings", /^New notes/], "notes-page"],
  ["About", ["Settings", /^About/], "about-page"],
  ["a server", ["Work"], "source-settings"],
  ["signing out", ["Work", "Sign out"], "ask-sheet"],
  ["Account", ["Work", /^Account/], "account-page"],
  ["a passkey", ["Work", /^Account/, "Pixel 9"], "thing-sheet"],
  ["Agent access", ["Work", /^Agent access/], "access-page"],
  ["Muted requests", ["Work", /^Agent access/, /^Muted requests/], "muted-sheet"],
  ["Devices", ["Work", /^Devices/], "devices-page"],
  ["a device", ["Work", /^Devices/, /^Firefox/], "thing-sheet"],
  ["Sharing", ["Work", /^Sharing/], "sharing-page"],
  ["a publishing server", ["Work", /^Sharing/, /^Mutex/], "host-sheet"],
  ["who can share", ["Work", /^Sharing/, /^Who can share/], "pick-sheet"],
  ["Server", ["Work", /^Server/], "server-page"],
  ["Pictures", ["Work", /^Server/, /^Pictures/], "pick-sheet"],
];

describe.each([
  ["light", 1, 390],
  ["dark", 1, 390],
  ["light", 2, 390],
  ["dark", 2, 344],
  ["light", 1, 700],
])("%s at %i× text, %i wide", (mode, fontScale, width) => {
  it.each(PLACES)("%s has a name and a role on every control", async (_place, way, there) => {
    Dimensions.set({ window: { ...Dimensions.get("window"), width, fontScale } });
    noteMocks.flags.set("cadenza.appearance", mode);
    await library(homelab, work);
    await press("More");
    for (const name of way) await press(name);
    expect(screen.getByTestId(there)).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });
});
