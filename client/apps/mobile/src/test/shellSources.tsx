// Fakes for the settings, sources and home component tests: a shell whose
// sources are fixed, with the actions that change them recorded, and a
// source scope whose push device id lives in memory.
import { jest } from "@jest/globals";
import type { ReactNode } from "react";
import { EMPTY_FILTER, type Source, type SourceLibrary } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { ShellContext, type Shell } from "../app/shell";
import { AppContext, type AppContextValue } from "../context";
import type { DeviceRegistration, DeviceRegistrations } from "../lib/pushRegistration";
import { SafeArea } from "./safeArea";

const EMPTY_LIBRARY = { loading: false, refreshing: false, error: null, filter: EMPTY_FILTER };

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
    current: () => saved?.deviceId ?? null,
  };
}

/**
 * A shell holding these sources (signedIn lists the ids signed in, each with
 * client), recording nav, toasts, appearance and the source actions.
 */
export function shellOf(
  list: Source[],
  opts: {
    signedIn?: string[];
    client?: Client;
    libs?: Partial<SourceLibrary>[];
    hostedOffBy?: Source;
    updateFor?: Source;
    over?: Partial<Shell>;
  } = {},
) {
  const libState = { ...EMPTY_LIBRARY, libs: opts.libs ?? [], allLibs: opts.libs ?? [] };
  const conns = Object.fromEntries(
    list.map((s) => [s.id, { source: s, signedIn: (opts.signedIn ?? []).includes(s.id), client: opts.client, sync: {}, files: {} }]),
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
    signOut: jest.fn(async (_id: string) => undefined),
  };
  const store = {
    getDevice: jest.fn(async (_id: string) => null),
    setDevice: jest.fn(async () => undefined),
    clearDevice: jest.fn(async () => undefined),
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

/** One source with this client and push device ids, as SourceScope gives it. */
export function InSourceWithDevices(props: { client: Client; devices: DeviceRegistrations; children: ReactNode }) {
  const value = { sourceId: "home", client: props.client, serverUrl: "http://cz.local", devices: props.devices, nav: () => undefined };
  return <AppContext.Provider value={value as unknown as AppContextValue}>{props.children}</AppContext.Provider>;
}
