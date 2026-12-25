import { describe, expect, it, vi } from "vitest";
import { RELAY_HANDLE_RENEW_BEFORE_MS, RELAY_HANDLE_TTL_MS } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import {
  disablePushRegistration,
  enablePushNotifications,
  ensurePushRegistration,
  needsRenewal,
  phonePushProblem,
  relayServerOf,
  type DeviceRegistration,
  type PushRegistrationDeps,
} from "./pushRegistration";

const T0 = Date.UTC(2026, 11, 16);
const SERVER = "s".repeat(43);
const CFG = { providers: ["relay", "webpush"], relay_url: "https://push.mutex.solutions", relay_server: SERVER };

type Answers = Record<string, unknown | ((opts: unknown) => unknown)>;
interface CallRecord {
  name: string;
  opts?: unknown;
}

function fakeClient(answers: Answers) {
  const calls: CallRecord[] = [];
  const call = async (name: string, opts?: unknown) => {
    calls.push({ name, opts });
    const answer = answers[name];
    if (answer instanceof Error) throw answer;
    return typeof answer === "function" ? (answer as (o: unknown) => unknown)(opts) : answer;
  };
  return { client: { call } as unknown as Client, calls };
}

function memDevices(initial: DeviceRegistration | null) {
  let saved = initial;
  const get = vi.fn(async () => saved);
  const set = vi.fn(async (registration: DeviceRegistration) => {
    saved = registration;
  });
  const clear = vi.fn(async () => {
    saved = null;
  });
  return { devices: { get, set, clear }, get, set, clear, current: () => saved };
}

function mockFetch(handle = "handle-new", status = 200) {
  return vi.fn(
    async (_url: RequestInfo | URL, _init?: RequestInit) =>
      new Response(JSON.stringify(status === 200 ? { handle } : { error: "no" }), { status }),
  );
}

function setup(opts: { answers: Answers; saved?: DeviceRegistration | null; now?: number; permission?: boolean; handle?: string }) {
  const { client, calls } = fakeClient(opts.answers);
  const mem = memDevices(opts.saved ?? null);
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

function bodyOf(calls: CallRecord[], name: string): unknown {
  return (calls.find((c) => c.name === name)?.opts as { body?: unknown } | undefined)?.body;
}

function paramsOf(calls: CallRecord[], name: string): unknown {
  return (calls.find((c) => c.name === name)?.opts as { params?: unknown } | undefined)?.params;
}

const activeDevice = (id: string, provider = "relay") => ({
  devices: [{ id, provider, name: "Pixel 9", created_at: T0, last_ok_at: T0 }],
});

const registrationAnswers = () => ({
  "push-config": CFG,
  "device-register": { device_id: "d-new" },
  "device-remove": {},
});

describe("needsRenewal", () => {
  const fresh: DeviceRegistration = { deviceId: "d", route: "relay", registeredAt: T0, expiresAt: T0 + RELAY_HANDLE_TTL_MS };

  it("waits until the last 14 days before a relay handle expires, and handles records without a lifetime", () => {
    expect(needsRenewal(fresh, fresh.expiresAt! - RELAY_HANDLE_RENEW_BEFORE_MS - 1)).toBe(false);
    expect(needsRenewal(fresh, fresh.expiresAt! - RELAY_HANDLE_RENEW_BEFORE_MS)).toBe(true);
    expect(needsRenewal(fresh, fresh.expiresAt! + 1)).toBe(true);
    expect(needsRenewal({ deviceId: "d", route: "relay" }, T0)).toBe(true);
    expect(needsRenewal({ deviceId: "d", route: "fcm", registeredAt: T0 }, T0)).toBe(false);
    expect(needsRenewal(fresh, T0, true)).toBe(true);
  });
});

describe("ensurePushRegistration", () => {
  it("re-mints a relay handle within the renewal window and replaces the old device", async () => {
    const expiresAt = T0 + RELAY_HANDLE_TTL_MS;
    const saved: DeviceRegistration = { deviceId: "d-old", route: "relay", registeredAt: T0, expiresAt };
    const now = expiresAt - RELAY_HANDLE_RENEW_BEFORE_MS + 1;
    const s = setup({
      saved,
      now,
      answers: { ...registrationAnswers(), devices: activeDevice("d-old") },
    });

    const out = await ensurePushRegistration(s.d);

    expect(out).toEqual({
      deviceId: "d-new",
      route: "relay",
      relayServer: SERVER,
      registeredAt: now,
      expiresAt: now + RELAY_HANDLE_TTL_MS,
    });
    expect(s.mem.set).toHaveBeenCalledWith(out);
    expect(s.fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = s.fetchMock.mock.calls[0]!;
    expect(url).toBe("https://push.mutex.solutions/v1/handles");
    expect(init).toMatchObject({ method: "POST", headers: { "content-type": "application/json" } });
    expect(JSON.parse(String(init?.body))).toEqual({ platform: "fcm", token: "native-token", server: SERVER });
    expect(bodyOf(s.calls, "device-register")).toEqual({
      provider: "relay",
      token: { handle: "handle-new" },
      name: "Pixel 9",
    });
    expect(paramsOf(s.calls, "device-remove")).toEqual({ id: "d-old" });
  });

  it("backfills the relay server id on a fresh registration without re-minting the handle", async () => {
    const saved: DeviceRegistration = {
      deviceId: "d-old",
      route: "relay",
      registeredAt: T0,
      expiresAt: T0 + RELAY_HANDLE_TTL_MS,
    };
    const s = setup({ saved, now: T0 + 1000, answers: { "push-config": CFG, devices: activeDevice("d-old") } });

    const out = await ensurePushRegistration(s.d);

    expect(out).toEqual({ ...saved, relayServer: SERVER });
    expect(s.mem.set).toHaveBeenCalledWith({ ...saved, relayServer: SERVER });
    expect(s.fetchMock).not.toHaveBeenCalled();
    expect(bodyOf(s.calls, "device-register")).toBeUndefined();
    expect(s.calls.map((c) => c.name)).toEqual(["devices", "push-config"]);
  });

  it("does not re-mint or reload a fresh relay registration that already has its server id", async () => {
    const saved: DeviceRegistration = {
      deviceId: "d-old",
      route: "relay",
      relayServer: SERVER,
      registeredAt: T0,
      expiresAt: T0 + RELAY_HANDLE_TTL_MS,
    };
    const s = setup({ saved, now: T0 + 1000, answers: { devices: activeDevice("d-old") } });

    const out = await ensurePushRegistration(s.d);

    expect(out).toEqual(saved);
    expect(s.fetchMock).not.toHaveBeenCalled();
    expect(s.mem.set).not.toHaveBeenCalled();
    expect(s.calls.map((c) => c.name)).toEqual(["devices"]);
  });

  it("resolves a missing relay server id from push-config for a tap arriving before backfill", async () => {
    const saved: DeviceRegistration = {
      deviceId: "d-old",
      route: "relay",
      registeredAt: T0,
      expiresAt: T0 + RELAY_HANDLE_TTL_MS,
    };
    const s = setup({ saved, answers: { "push-config": CFG } });

    expect(await relayServerOf(s.d.client, s.d.devices)).toBe(SERVER);
    expect(s.mem.set).toHaveBeenCalledWith({ ...saved, relayServer: SERVER });
    expect(s.fetchMock).not.toHaveBeenCalled();
    expect(bodyOf(s.calls, "device-register")).toBeUndefined();
  });

  it("re-mints when the server reports the device gone after a 410", async () => {
    const saved: DeviceRegistration = {
      deviceId: "d-old",
      route: "relay",
      registeredAt: T0,
      expiresAt: T0 + RELAY_HANDLE_TTL_MS,
    };
    const s = setup({
      saved,
      now: T0 + 1000,
      answers: {
        ...registrationAnswers(),
        devices: { devices: [] },
        notifications: {
          items: [
            {
              id: "n1",
              device: "d-old",
              provider: "relay",
              kind: "question",
              title: "Pick a colour",
              body: "",
              status: "failed",
              error: "device no longer registered; disabled",
              created_at: T0,
            },
          ],
        },
      },
    });

    const out = await ensurePushRegistration(s.d);

    expect(out).toEqual({
      deviceId: "d-new",
      route: "relay",
      relayServer: SERVER,
      registeredAt: T0 + 1000,
      expiresAt: T0 + 1000 + RELAY_HANDLE_TTL_MS,
    });
    expect(s.fetchMock).toHaveBeenCalledTimes(1);
    expect(paramsOf(s.calls, "device-remove")).toEqual({ id: "d-old" });
  });

  it("migrates a legacy registration without route or lifetime for a relay device", async () => {
    const s = setup({
      saved: { deviceId: "d-old" },
      answers: { ...registrationAnswers(), devices: activeDevice("d-old") },
    });

    const out = await ensurePushRegistration(s.d);

    expect(out).toEqual({
      deviceId: "d-new",
      route: "relay",
      relayServer: SERVER,
      registeredAt: T0,
      expiresAt: T0 + RELAY_HANDLE_TTL_MS,
    });
    expect(s.fetchMock).toHaveBeenCalledTimes(1);
    expect(paramsOf(s.calls, "device-remove")).toEqual({ id: "d-old" });
  });

  it("records the route of a legacy native-token registration without re-minting", async () => {
    const s = setup({ saved: { deviceId: "d-old" }, answers: { devices: activeDevice("d-old", "fcm") } });

    const out = await ensurePushRegistration(s.d);

    expect(out).toEqual({ deviceId: "d-old", route: "fcm" });
    expect(s.mem.set).toHaveBeenCalledWith({ deviceId: "d-old", route: "fcm" });
    expect(s.fetchMock).not.toHaveBeenCalled();
  });

  it("stays quiet when the OS notification permission is off", async () => {
    const saved: DeviceRegistration = { deviceId: "d-old", route: "relay", registeredAt: T0, expiresAt: T0 + 1 };
    const s = setup({ saved, permission: false, answers: {} });

    expect(await ensurePushRegistration(s.d)).toBeNull();
    expect(s.calls).toEqual([]);
    expect(s.mem.set).not.toHaveBeenCalled();
    expect(s.mem.clear).not.toHaveBeenCalled();
  });

  it("forgets a device the owner removed elsewhere instead of re-adding it", async () => {
    const saved: DeviceRegistration = {
      deviceId: "d-old",
      route: "relay",
      registeredAt: T0,
      expiresAt: T0 + RELAY_HANDLE_TTL_MS,
    };
    const s = setup({ saved, answers: { devices: { devices: [] }, notifications: { items: [] } } });

    expect(await ensurePushRegistration(s.d)).toBeNull();
    expect(s.mem.clear).toHaveBeenCalledTimes(1);
    expect(s.fetchMock).not.toHaveBeenCalled();
  });
});

describe("enablePushNotifications", () => {
  it("asks for permission and stores the relay handle's minted time and expiry", async () => {
    const s = setup({ answers: registrationAnswers(), handle: "manual-handle" });

    const out = await enablePushNotifications(s.d);

    expect(out).toEqual({
      deviceId: "d-new",
      route: "relay",
      relayServer: SERVER,
      registeredAt: T0,
      expiresAt: T0 + RELAY_HANDLE_TTL_MS,
    });
    expect(s.mem.set).toHaveBeenCalledWith(out);
    expect(s.d.askPermission).toHaveBeenCalledTimes(1);
    expect(bodyOf(s.calls, "device-register")).toEqual({
      provider: "relay",
      token: { handle: "manual-handle" },
      name: "Pixel 9",
    });
  });

  it("stores a native-token route without an expiry", async () => {
    const s = setup({ answers: { "push-config": { providers: ["expo"] }, "device-register": { device_id: "d-expo" } } });
    s.d.hasExpoProject = true;

    const out = await enablePushNotifications(s.d);

    expect(out).toEqual({ deviceId: "d-expo", route: "expo", registeredAt: T0 });
    expect(s.nativeToken).toHaveBeenCalledWith("expo");
    expect(s.fetchMock).not.toHaveBeenCalled();
  });

  it("does not touch the old device when the server reuses the same id", async () => {
    const saved: DeviceRegistration = { deviceId: "d-same", route: "expo", registeredAt: T0 - 1000 };
    const s = setup({
      saved,
      answers: { "push-config": { providers: ["expo"] }, "device-register": { device_id: "d-same" } },
    });
    s.d.hasExpoProject = true;

    await enablePushNotifications(s.d);

    expect(paramsOf(s.calls, "device-remove")).toBeUndefined();
  });
});

describe("disablePushRegistration", () => {
  const saved: DeviceRegistration = { deviceId: "d-old", route: "relay", registeredAt: T0, expiresAt: T0 + RELAY_HANDLE_TTL_MS };

  it("keeps the registration when removal fails, then forgets it on retry", async () => {
    const offline = setup({ saved, answers: { "device-remove": new Error("Offline") } });
    await expect(disablePushRegistration(offline.d)).rejects.toThrow("Offline");
    expect(offline.mem.clear).not.toHaveBeenCalled();
    expect(offline.mem.current()).toEqual(saved);

    const answers = { "device-remove": undefined };
    const online = setup({ saved: offline.mem.current(), answers });
    await disablePushRegistration(online.d);
    expect(paramsOf(online.calls, "device-remove")).toEqual({ id: "d-old" });
    expect(online.mem.clear).toHaveBeenCalledTimes(1);
    expect(online.mem.current()).toBeNull();
  });

  it("does nothing when this phone is not registered", async () => {
    const s = setup({ answers: {} });
    await disablePushRegistration(s.d);
    expect(s.calls).toEqual([]);
    expect(s.mem.clear).not.toHaveBeenCalled();
  });

  it("clears the registration when the device is already gone on the server", async () => {
    const s = setup({ saved, answers: { "device-remove": new ApiError("not_found", "No such device", 404) } });
    await expect(disablePushRegistration(s.d)).resolves.toBeUndefined();
    expect(s.mem.clear).toHaveBeenCalledTimes(1);
    expect(s.mem.current()).toBeNull();
  });
});

describe("overlapping push operations", () => {
  function server() {
    const active: string[] = [];
    const removed: string[] = [];
    const answers: Answers = {
      devices: () => ({ devices: active.map((id) => ({ id, provider: "relay", name: "Pixel 9", created_at: T0, last_ok_at: T0 })) }),
      notifications: { items: [] },
      "push-config": CFG,
      "device-register": () => {
        active.push("d-new");
        return { device_id: "d-new" };
      },
      "device-remove": (o: unknown) => {
        const id = (o as { params: { id: string } }).params.id;
        removed.push(id);
        const i = active.indexOf(id);
        if (i >= 0) active.splice(i, 1);
        return {};
      },
    };
    return { active, removed, answers };
  }

  it("waits for a renewal before disabling, so the replacement device is removed too", async () => {
    const state = server();
    state.active.push("d-old");
    const saved: DeviceRegistration = { deviceId: "d-old", route: "relay", registeredAt: T0, expiresAt: T0 + 1000 };
    const s = setup({ saved, now: T0 + 5000, answers: state.answers });
    let reached!: () => void;
    let release!: () => void;
    const atFetch = new Promise<void>((r) => {
      reached = r;
    });
    s.d.fetch = vi.fn(async () => {
      reached();
      await new Promise<void>((r) => {
        release = r;
      });
      return new Response(JSON.stringify({ handle: "handle-new" }), { status: 200 });
    }) as unknown as typeof fetch;

    const renewal = ensurePushRegistration(s.d);
    await atFetch;
    const disabling = disablePushRegistration(s.d);
    await Promise.resolve();
    expect(state.removed).toEqual([]);
    release();
    await Promise.all([renewal, disabling]);

    expect(state.removed).toEqual(["d-old", "d-new"]);
    expect(state.active).toEqual([]);
    expect(s.mem.current()).toBeNull();
  });

  it("waits for enable to register before disabling, leaving no device active on the server", async () => {
    const state = server();
    const s = setup({ answers: state.answers });
    let reached!: () => void;
    let release!: () => void;
    const atPermission = new Promise<void>((r) => {
      reached = r;
    });
    s.d.askPermission = async () => {
      reached();
      await new Promise<void>((r) => {
        release = r;
      });
    };

    const enabling = enablePushNotifications(s.d);
    await atPermission;
    const disabling = disablePushRegistration(s.d);
    await Promise.resolve();
    expect(state.active).toEqual([]);
    release();
    await Promise.all([enabling, disabling]);

    expect(state.removed).toEqual(["d-new"]);
    expect(state.active).toEqual([]);
    expect(s.mem.current()).toBeNull();
  });
});

describe("why a phone can't get notifications", () => {
  const nxdomain = vi.fn(async () => Promise.reject(new TypeError("A server with the specified hostname could not be found.")));
  const unreachable = { fetch: nxdomain as unknown as typeof fetch };

  it("asks for the server's owner when the relay is off there, on Android as on iPhone", async () => {
    const { d, fetchMock } = setup({ answers: { "push-config": { providers: ["webpush"] } } });
    expect(await phonePushProblem(d)).toBe("This server can't send to phones yet. Ask its owner to turn on the push relay or Firebase.");
    expect(await phonePushProblem({ ...d, os: "ios" })).toBe(
      "This server can't send to iPhones yet. Ask its owner to turn on the push relay.",
    );
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("says the official relay can't be reached", async () => {
    const { d } = setup({ answers: registrationAnswers() });
    expect(await phonePushProblem({ ...d, ...unreachable })).toMatch(/^Can't reach the push relay/);
    expect(nxdomain).toHaveBeenCalledWith("https://push.mutex.solutions/", expect.objectContaining({ method: "GET" }));
  });

  it("is nothing when the relay answers, or when the server doesn't use it", async () => {
    const { d } = setup({ answers: registrationAnswers() });
    expect(await phonePushProblem(d)).toBeNull();
    const fcm = setup({ answers: { "push-config": { providers: ["fcm"] } } });
    expect(await phonePushProblem({ ...fcm.d, ...unreachable })).toBeNull();
  });

  it("says so too when the relay takes the call and never answers, in Settings and when turning it on", async () => {
    vi.useFakeTimers();
    try {
      const { d } = setup({ answers: registrationAnswers() });
      const hanging = { ...d, fetch: (() => new Promise<Response>(() => undefined)) as typeof fetch };
      const why = vi.fn();
      const failed = vi.fn();
      void phonePushProblem(hanging).then(why);
      void enablePushNotifications(hanging).catch((e: Error) => failed(e.message));
      await vi.advanceTimersByTimeAsync(30_000);
      expect(why).toHaveBeenCalledWith(expect.stringMatching(/^Can't reach the push relay/));
      expect(failed).toHaveBeenCalledWith(expect.stringMatching(/^Can't reach the push relay/));
    } finally {
      vi.useRealTimers();
    }
  });

  it("turning it on says the relay can't be reached, never the raw fetch error", async () => {
    const { d } = setup({ answers: registrationAnswers() });
    await expect(enablePushNotifications({ ...d, ...unreachable })).rejects.toThrow(/^Can't reach the push relay/);
  });
});
