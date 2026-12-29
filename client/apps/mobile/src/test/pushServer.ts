// A phone and a server for the tests of push registration (lib/pushRegistration.ts): answers by route, a registration in memory.
import { vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { DeviceRegistration, PushRegistrationDeps } from "../lib/pushRegistration";
import { shortHash } from "../lib/shortHash";

export const T0 = Date.UTC(2026, 11, 16);
export const SERVER = "s".repeat(43);
export const CFG = { providers: ["relay", "webpush"], relay_url: "https://push.mutex.solutions", relay_server: SERVER };

/** What a registration keeps of the token the phone says in these tests. */
export const tokenHash = shortHash("native-token");

export type Answers = Record<string, unknown | ((opts: unknown) => unknown)>;
interface CallRecord {
  name: string;
  opts?: unknown;
}

export function fakeClient(answers: Answers) {
  const calls: CallRecord[] = [];
  const call = async (name: string, given?: { body?: object; last?: () => object | undefined }) => {
    // As the real client: what is chosen last goes into the body as the request leaves.
    const { last, ...rest } = given ?? {};
    const more = last?.();
    const opts = given && (more ? { ...rest, body: { ...rest.body, ...more } } : rest);
    calls.push({ name, opts });
    const answer = answers[name];
    if (answer instanceof Error) throw answer;
    return typeof answer === "function" ? (answer as (o: unknown) => unknown)(opts) : answer;
  };
  return { client: { call, authHeaders: () => ({ Authorization: "Bearer t" }) } as unknown as Client, calls };
}

function memDevices(initial: DeviceRegistration | null, wanted = false, paused = false) {
  let saved = initial;
  const get = vi.fn(async () => saved);
  const set = vi.fn(async (registration: DeviceRegistration) => {
    saved = registration;
  });
  const clear = vi.fn(async () => {
    saved = null;
  });
  const forget = vi.fn(async () => {
    saved = null;
  });
  const pause = vi.fn(async () => {
    saved = null;
  });
  return {
    devices: { get, set, clear, forget, wanted: async () => wanted, paused: async () => paused, pause, still: () => true, queue: {} },
    get,
    set,
    clear,
    forget,
    pause,
    current: () => saved,
  };
}

function mockFetch(handle = "handle-new", status = 200) {
  return vi.fn(
    async (_url: RequestInfo | URL, _init?: RequestInit) =>
      new Response(JSON.stringify(status === 200 ? { handle } : { error: "no" }), { status }),
  );
}

export function setup(opts: {
  answers: Answers;
  saved?: DeviceRegistration | null;
  now?: number;
  permission?: boolean;
  handle?: string;
  wanted?: boolean;
  paused?: boolean;
}) {
  const { client, calls } = fakeClient(opts.answers);
  const mem = memDevices(opts.saved ?? null, opts.wanted, opts.paused);
  const fetchMock = mockFetch(opts.handle);
  const nativeToken = vi.fn(async () => "native-token");
  const d: PushRegistrationDeps = {
    client,
    devices: mem.devices,
    now: () => opts.now ?? T0,
    os: "android",
    hasExpoProject: false,
    deviceName: "Pixel 9",
    fetch: fetchMock as unknown as typeof fetch,
    askPermission: vi.fn(async () => undefined),
    hasPermission: vi.fn(async () => opts.permission ?? true),
    nativeToken,
  };
  return { d, mem, calls, fetchMock, nativeToken };
}

export function bodyOf(calls: CallRecord[], name: string): unknown {
  return (calls.find((c) => c.name === name)?.opts as { body?: unknown } | undefined)?.body;
}

export function paramsOf(calls: CallRecord[], name: string): unknown {
  return (calls.find((c) => c.name === name)?.opts as { params?: unknown } | undefined)?.params;
}

export const activeDevice = (id: string, provider = "relay") => ({
  devices: [{ id, provider, name: "Pixel 9", created_at: T0, last_ok_at: T0 }],
});

export const registrationAnswers = () => ({
  "push-config": CFG,
  "device-register": { device_id: "d-new" },
  "device-remove": {},
});
