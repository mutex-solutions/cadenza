// Fakes for the settings, sources and home component tests: a shell whose
// sources are fixed, with the actions that change them recorded, and a
// source scope whose push device id lives in memory.
import { jest } from "@jest/globals";
import type { ReactNode } from "react";
import { EMPTY_FILTER, type Source, type SourceLibrary } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { ShellContext, type Shell } from "../app/shell";
import type { DeviceRegistration, DeviceRegistrations } from "../lib/pushRegistration";
import type { Disk } from "../lib/kept/disk";
import { KeptDrafts } from "../lib/kept/drafts";
import { fakeDisk } from "./disk";
import { SafeArea } from "./safeArea";
import { fakeClient } from "./source";

const EMPTY_LIBRARY = { loading: false, refreshing: false, error: null, filter: EMPTY_FILTER };

/** What the source id keeps of its drafts: on a disk of its own, unless given. */
export const keptDrafts = (o: { client?: Client; disks?: Record<string, Disk> }, id: string) =>
  new KeptDrafts({ client: o.client ?? fakeClient({ drafts: { drafts: [] } }).client, disk: o.disks?.[id] ?? fakeDisk() });

/** A source at url, named after its host unless named. */
export function aSource(url: string, name?: string): Source {
  const host = new URL(url).host;
  return { id: host, name: name ?? host, url, addedAt: 0 };
}

/** This phone's push registration for one source, in memory. */
export function memDeviceIds(initial: string | null = null): DeviceRegistrations & { current: () => string | null } {
  let saved: DeviceRegistration | null = initial ? { deviceId: initial } : null;
  return {
    get: jest.fn(async () => saved),
    set: jest.fn(async (registration: DeviceRegistration) => {
      saved = registration;
    }),
    clear: jest.fn(async () => {
      saved = null;
    }),
    forget: jest.fn(async () => {
      saved = null;
    }),
    wanted: async () => false,
    paused: async () => false,
    pause: async () => undefined,
    still: () => true,
    queue: {},
    current: () => saved?.deviceId ?? null,
  };
}

/** Nothing kept of any server's notification settings. */
const NO_NOTIFY_SETTINGS = {
  notifySettings: async () => ({}),
  changeNotifySettings: async () => ({}),
  onNotifySettings: () => () => undefined,
};

/**
 * A shell holding these sources (signedIn lists the ids signed in, each with
 * client), recording nav, toasts, appearance and the source actions.
 */
export function shellOf(
  list: Source[],
  opts: {
    signedIn?: string[];
    client?: Client;
    /** What each source keeps on the phone, by id; nothing when not given. */
    disks?: Record<string, Disk>;
    libs?: Partial<SourceLibrary>[];
    hostedOffBy?: Source;
    updateFor?: Source;
    over?: Partial<Shell>;
  } = {},
) {
  const libState = { ...EMPTY_LIBRARY, libs: opts.libs ?? [], allLibs: opts.libs ?? [] };
  const conns = Object.fromEntries(
    list.map((s) => [
      s.id,
      {
        source: s,
        signedIn: (opts.signedIn ?? []).includes(s.id),
        client: opts.client,
        drafts: keptDrafts(opts, s.id),
        sync: {},
        files: {},
      },
    ]),
  );
  const sources = {
    list,
    conns,
    hostedOffBy: opts.hostedOffBy,
    updateFor: opts.updateFor,
    library: {
      subscribe: () => () => undefined,
      getState: () => libState,
      reload: jest.fn(async (_id?: string) => undefined),
      removed: jest.fn((_id: string, _artifact: string) => undefined),
      returned: jest.fn((_id: string, _artifact: string) => undefined),
    },
    add: jest.fn(async () => list[0]),
    rename: jest.fn(async (_id: string, _name: string) => undefined),
    remove: jest.fn(async (_id: string) => undefined),
    signOut: jest.fn(async (_id: string, _comingBack?: boolean) => undefined),
  };
  const store = {
    getDevice: jest.fn(async (_id: string) => null),
    setDevice: jest.fn(async () => undefined),
    clearDevice: jest.fn(async () => undefined),
    forgetDevice: jest.fn(async () => undefined),
    wantsDevice: jest.fn(async () => false),
    pauseDevice: jest.fn(async () => undefined),
    notificationsOff: jest.fn(async () => false),
    setNotificationsOff: jest.fn(async (_off: boolean) => undefined),
    notificationTests: jest.fn(async () => []),
    addNotificationTests: jest.fn(async () => undefined),
    signInOf: () => 0,
    ...NO_NOTIFY_SETTINGS,
    notifyKept: jest.fn(async (_id: string) => ({ record: null, answer: null })),
  };
  const shell = {
    sources,
    store,
    nav: jest.fn(),
    appearance: "auto",
    setAppearance: jest.fn(),
    look: { style: "terminal", scheme: "cadenza", font: "geist", textSize: "m" },
    setLook: jest.fn(),
    toast: jest.fn(),
    news: jest.fn(),
    ...opts.over,
  };
  function Wrapper(props: { children: ReactNode }) {
    return (
      <SafeArea>
        <ShellContext.Provider value={shell as unknown as Shell}>{props.children}</ShellContext.Provider>
      </SafeArea>
    );
  }
  return { shell, sources, Wrapper };
}
