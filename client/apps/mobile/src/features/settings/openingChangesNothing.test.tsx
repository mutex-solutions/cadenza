// Every page of the settings, opened and read again with a server that has something to show on each: a person who only
// looks changes nothing. The Notifications page has the same test beside its others.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { AppState } from "react-native";
import type { ReactNode } from "react";
import { SYNC_OFF } from "@cadenza/app-state";
import type { Shell } from "../../app/shell";
import { changesSent } from "../../test/changesSent";
import { noteMocks } from "../../test/noteMocks";
import { aSource, shellOf } from "../../test/shellSources";
import { LOCAL, PUBLIC } from "../../test/settingsPage";
import { serverOf } from "../../test/source";
import { PhonePage } from "./PhonePage";
import { SettingsScreen } from "./SettingsScreen";
import { SourcePageScreen } from "./SourcePageScreen";
import { SourceScreen } from "./SourceScreen";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../../native/notifications", () => ({ systemLimit: async () => null, pushProblem: async () => null }));
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../note/notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.3.17", nativeBuildVersion: "1" }));

const HOME = aSource("https://home.test", "homelab");
const device = { id: "d1", name: "Pixel 9", last_seen_at: 1, last_used_at: 1, provider: "relay", created_at: 1, last_ok_at: 1 };
const ANSWERS = {
  access: { level: 2, agents_edit: "own" },
  passkeys: { passkeys: [{ id: "k1", name: "Pixel 9", synced: true, created_at: 1 }] },
  "trusted-devices": { devices: [device] },
  "trusted-device-requests": { requests: [{ id: "r1", code: "AB12", name: "iPad", created_at: 1, expires_at: 9e15 }] },
  "signin-devices": { devices: [device] },
  devices: { devices: [device] },
  notifications: { items: [] },
  machines: { machines: [{ id: "m1", name: "laptop", created_at: 1, last_seen_at: 1, sessions: 1 }] },
  sessions: { sessions: [{ id: "s1", machine_id: "m1", machine: "laptop", agent: "codex", created_at: 1, last_used_at: 1 }] },
  mutes: { mutes: [{ id: "x1", scope: "machine", subject_id: "m1", created_at: 1 }] },
  grants: { grants: [] },
  retention: { archived_days: 30, agents_archive_others: false },
  pictures: { keep_sharp: false },
  "share-hosts": { hosts: [{ id: "h1", name: "Mutex", url: "https://mutex.test", agents_may_publish: true, copies: [], created_at: 0 }] },
  "agent-links": { copies: [] },
  usage: { artifacts: 1, max_artifacts: 0, bytes: 1, max_bytes: 0 },
  "signin-settings": { owner_password: true, owner_password_only: false, home_password: false },
  people: { handle: "mai", name: "Mai", who_can_send: "approve", contacts: [], blocked: [], sent_to: [] },
  "settings-mentions": { level: "view" },
  "security-log": { entries: [] },
  "email-address": { email: "mai@example.com", verified: true },
};

const pages: [string, () => ReactNode][] = [
  ["Settings", () => <SettingsScreen />],
  ["a server's own page", () => <SourceScreen sourceId={HOME.id} />],
  ...(["appearance", "notes", "sync", "about"] as const).map((p): [string, () => ReactNode] => [p, () => <PhonePage page={p} />]),
  ...(["account", "access", "devices", "sharing", "server"] as const).map((p): [string, () => ReactNode] => [
    p,
    () => <SourcePageScreen sourceId={HOME.id} page={p} />,
  ]),
];

let back: Set<(state: string) => void>;
beforeEach(() => {
  noteMocks.reset();
  back = new Set();
  jest.spyOn(AppState, "addEventListener").mockImplementation((_type, f) => {
    back.add(f as (s: string) => void);
    return { remove: () => back.delete(f as (s: string) => void) } as unknown as ReturnType<typeof AppState.addEventListener>;
  });
});
afterEach(() => void jest.restoreAllMocks());

it.each(pages.flatMap(([name, page]) => [LOCAL, PUBLIC].map((version) => [name, version.mode, page, version] as const)))(
  "opening %s changes nothing on a %s server",
  async (_name, _mode, page, version) => {
    const { client, call } = serverOf({ version, me: { owner_id: "o", role: "owner", email: "mai@example.com" }, ...ANSWERS });
    const sync = { choice: { ...SYNC_OFF, on: true, through: HOME.url, joined: true }, last: 1, syncNow: jest.fn(), setChoice: jest.fn() };
    const { shell, sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client, over: { settingsSync: sync as never } });
    const hearing = new Set<(id: string) => void>();
    Object.assign(sources, { modes: {}, onChange: (f: (id: string) => void) => (hearing.add(f), () => hearing.delete(f)) });
    Object.assign(sources.conns[HOME.id]!, {
      sync: { onChange: () => () => undefined, subscribe: () => () => undefined, getState: () => ({}) },
    });
    const settle = () => act(async () => void (await new Promise((done) => setTimeout(done, 0))));
    await render(<>{page()}</>, { wrapper: Wrapper });
    await settle();
    // Read again: the app comes back, and the server says that changes were missed.
    await act(async () => {
      back.forEach((f) => f("active"));
      hearing.forEach((f) => f(HOME.id));
    });
    await settle();
    await screen.unmount();
    expect(changesSent(call)).toEqual([]);
    for (const change of [
      sync.setChoice,
      sync.syncNow,
      sources.rename,
      sources.signOut,
      sources.remove,
      shell.setLook,
      shell.setAppearance,
    ])
      expect(change as jest.Mock).not.toHaveBeenCalled();
    expect(jest.mocked(shell.store.setNotificationsOff as Shell["store"]["setNotificationsOff"])).not.toHaveBeenCalled();
  },
);
