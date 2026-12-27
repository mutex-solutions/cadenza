import { describe, expect, it, vi } from "vitest";
import { heardFeatures, readVersion, RELAY_HANDLE_RENEW_BEFORE_MS, RELAY_HANDLE_TTL_MS } from "@cadenza/app-state";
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
import { shortHash } from "./shortHash";

const T0 = Date.UTC(2026, 11, 16);
const SERVER = "s".repeat(43);
const CFG = { providers: ["relay", "webpush"], relay_url: "https://push.mutex.solutions", relay_server: SERVER };

/** What a registration keeps of the token the phone says in these tests. */
const tokenHash = shortHash("native-token");

type Answers = Record<string, unknown | ((opts: unknown) => unknown)>;
interface CallRecord {
  name: string;
  opts?: unknown;
}

function fakeClient(answers: Answers) {
  const calls: CallRecord[] = [];
  const call = async (name: string, given?: { body?: object; last?: () => object | undefined }) => {
    // As the real client: what is chosen last goes into the body as the request leaves.
    const { last, ...rest } = given ?? {};
    const opts = given && (last ? { ...rest, body: { ...rest.body, ...last() } } : rest);
    calls.push({ name, opts });
    const answer = answers[name];
    if (answer instanceof Error) throw answer;
    return typeof answer === "function" ? (answer as (o: unknown) => unknown)(opts) : answer;
  };
  return { client: { call } as unknown as Client, calls };
}

function memDevices(initial: DeviceRegistration | null, wanted = false) {
  let saved = initial;
  const get = vi.fn(async () => saved);
  const set = vi.fn(async (registration: DeviceRegistration) => {
    saved = registration;
  });
  const clear = vi.fn(async () => {
    saved = null;
  });
  return { devices: { get, set, clear, wanted: async () => wanted, queue: {} }, get, set, clear, current: () => saved };
}

function mockFetch(handle = "handle-new", status = 200) {
  return vi.fn(
    async (_url: RequestInfo | URL, _init?: RequestInit) =>
      new Response(JSON.stringify(status === 200 ? { handle } : { error: "no" }), { status }),
  );
}

function setup(opts: {
  answers: Answers;
  saved?: DeviceRegistration | null;
  now?: number;
  permission?: boolean;
  handle?: string;
  wanted?: boolean;
}) {
  const { client, calls } = fakeClient(opts.answers);
  const mem = memDevices(opts.saved ?? null, opts.wanted);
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
  it("updates a saved native registration when its server starts offering keys", async () => {
    const s = setup({
      saved: { deviceId: "d", route: "fcm" },
      answers: {
        devices: activeDevice("d", "fcm"),
        version: { features: ["agent-keys"] },
        "push-config": { providers: ["fcm"] },
        "device-register": { device_id: "d" },
      },
    });
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    heardFeatures(s.d.client, ["agent-keys"]);
    await ensurePushRegistration(s.d);
    expect(bodyOf(s.calls, "device-register")).toEqual({ provider: "fcm", token: "native-token", name: "Pixel 9", keys: true });
  });

  it("takes keys back when the source withdraws them while this phone reads how it sends", async () => {
    const s = setup({
      // Without the id of the relay's server, so push-config is read though the handle is not due.
      saved: { deviceId: "d-old", route: "relay", registeredAt: T0, expiresAt: T0 + RELAY_HANDLE_TTL_MS, keys: true },
      answers: {
        ...registrationAnswers(),
        devices: activeDevice("d-old"),
        version: () => ({ features: withdrawn ? [] : ["agent-keys"] }),
        "push-config": () => {
          withdrawn = true;
          heardFeatures(s.d.client, []);
          return CFG;
        },
      },
    });
    let withdrawn = false;
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    heardFeatures(s.d.client, ["agent-keys"]);
    await ensurePushRegistration(s.d);
    expect(bodyOf(s.calls, "device-register")).toMatchObject({ provider: "relay" });
    expect(bodyOf(s.calls, "device-register")).not.toHaveProperty("keys");
    expect(s.mem.current()).not.toHaveProperty("keys");
  });

  it("tells the server about keys once, takes it back when they go, and waits while nobody knows", async () => {
    let features: string[] | Error = ["agent-keys"];
    const s = setup({
      saved: { deviceId: "d", route: "fcm" },
      answers: {
        devices: activeDevice("d", "fcm"),
        version: () => {
          if (features instanceof Error) throw features;
          return { features };
        },
        "push-config": { providers: ["fcm"] },
        "device-register": { device_id: "d" },
      },
    });
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    const registered = async () => {
      s.calls.length = 0;
      await ensurePushRegistration(s.d);
      return s.calls.filter((c) => c.name === "device-register").map((c) => (c.opts as { body: { keys?: boolean } }).body.keys);
    };
    // Never heard: not even asked.
    expect(await registered()).toEqual([]);
    expect(s.calls.map((c) => c.name)).toEqual(["devices"]);
    heardFeatures(s.d.client, ["agent-keys"]);
    expect(await registered()).toEqual([true]);
    expect(s.mem.current()?.keys).toBe(true);
    expect(await registered()).toEqual([]);
    features = new Error("offline");
    expect(await registered()).toEqual([]);
    expect(s.mem.current()?.keys).toBe(true);
    features = [];
    expect(await registered()).toEqual([undefined]);
    expect(s.mem.current()).not.toHaveProperty("keys");
    expect(await registered()).toEqual([]);
  });

  it("keeps that it still has to tell when the server refuses the registration", async () => {
    const s = setup({
      saved: { deviceId: "d", route: "fcm" },
      answers: {
        devices: activeDevice("d", "fcm"),
        version: { features: ["agent-keys"] },
        "push-config": { providers: ["fcm"] },
        "device-register": new Error("offline"),
      },
    });
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    heardFeatures(s.d.client, ["agent-keys"]);
    await expect(ensurePushRegistration(s.d)).rejects.toThrow("offline");
    expect(s.mem.current()).toEqual({ deviceId: "d", route: "fcm" });
  });

  it("still says that it shows requests for keys when its handle is renewed before the source has said anything", async () => {
    const saved: DeviceRegistration = {
      deviceId: "d-old",
      route: "relay",
      relayServer: SERVER,
      registeredAt: T0,
      expiresAt: T0 + 1,
      keys: true,
    };
    const s = setup({
      saved,
      answers: { ...registrationAnswers(), devices: activeDevice("d-old"), version: { features: ["agent-keys"] } },
    });
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    // The app just started: it renews at once, while it asks the source what it is.
    await ensurePushRegistration(s.d);
    expect(bodyOf(s.calls, "device-register")).toMatchObject({ provider: "relay", keys: true });
    expect(s.mem.current()?.keys).toBe(true);
  });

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
      tokenHash,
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
    await vi.waitFor(() => expect(s.mem.set).toHaveBeenCalledWith({ ...saved, relayServer: SERVER }));
    expect(s.fetchMock).not.toHaveBeenCalled();
    expect(bodyOf(s.calls, "device-register")).toBeUndefined();
  });

  it("a tapped notification that asks for the relay's id leaves what the phone registered with meanwhile", async () => {
    const saved: DeviceRegistration = { deviceId: "d-old", route: "relay", registeredAt: T0, expiresAt: T0 + 1000 };
    let answer!: (cfg: unknown) => void;
    let first = true;
    const s = setup({
      saved,
      now: T0 + 5000,
      answers: {
        ...registrationAnswers(),
        devices: activeDevice("d-old"),
        version: { features: ["agent-keys"] },
        "push-config": () => {
          if (!first) return CFG;
          first = false;
          return new Promise((done) => (answer = done));
        },
      },
    });
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    heardFeatures(s.d.client, ["agent-keys"]);
    const asked = relayServerOf(s.d.client, s.d.devices);
    await vi.waitFor(() => expect(answer).toBeDefined());
    const registered = await ensurePushRegistration(s.d);
    expect(registered).toMatchObject({ deviceId: "d-new", keys: true });
    answer(CFG);
    expect(await asked).toBe(SERVER);
    // Runs after what the tap left to write.
    await ensurePushRegistration({ ...s.d, hasPermission: async () => false });
    expect(s.mem.current()).toEqual(registered);
  });

  it.each([false, true])("keeps a renewal when a tap adds the relay id (source renamed: %s)", async (renamed) => {
    let answer!: (value: { device_id: string }) => void;
    let sent!: () => void;
    const pending = new Promise<void>((done) => (sent = done));
    const s = setup({
      saved: { deviceId: "d-old", route: "relay" },
      answers: {
        ...registrationAnswers(),
        devices: activeDevice("d-old"),
        "device-register": () => {
          sent();
          return new Promise((done) => (answer = done));
        },
      },
    });
    Object.assign(s.d.client, { baseUrl: "https://home.example.com" });
    let writing!: () => void;
    const write = new Promise<void>((done) => (writing = done));
    const renewing = ensurePushRegistration({
      ...s.d,
      devices: {
        ...s.d.devices,
        set: (registration) => {
          writing();
          return s.mem.set(registration);
        },
      },
    });
    await pending;
    // A rename replaces the client, not the device record. Let the renewal submit its write
    // while storage is returning the tap's second read, the one used to add the relay id.
    const client = renamed ? { ...s.d.client } : s.d.client;
    let first = true;
    const devices = {
      ...s.d.devices,
      get: async () => {
        const saved = s.mem.current();
        if (!first) await write;
        first = false;
        return saved;
      },
    };
    expect(await relayServerOf(client, devices)).toBe(SERVER);
    answer({ device_id: "d-new" });
    const registered = await renewing;
    expect(registered?.deviceId).toBe("d-new");
    await ensurePushRegistration({ ...s.d, client, hasPermission: async () => false });
    expect(s.mem.current()).toEqual(registered);
  });

  it("a registration that starts while the relay's id is being written is not written over", async () => {
    const saved: DeviceRegistration = { deviceId: "d-old", route: "relay", registeredAt: T0, expiresAt: T0 + 1000 };
    const s = setup({ saved, now: T0 + 5000, answers: { ...registrationAnswers(), devices: activeDevice("d-old") } });
    let reads = 0;
    let goOn!: () => void;
    const held = new Promise<void>((done) => (goOn = done));
    const devices = {
      ...s.d.devices,
      get: async () => {
        const now = s.mem.current();
        // The second read is the one before the write.
        if (++reads === 2) await held;
        return now;
      },
    };
    expect(await relayServerOf(s.d.client, devices)).toBe(SERVER);
    await vi.waitFor(() => expect(reads).toBe(2));
    const registering = ensurePushRegistration({ ...s.d, devices });
    // As far as each gets by itself.
    const settled = () => new Promise((done) => setTimeout(done, 0));
    await settled();
    goOn();
    const registered = await registering;
    await settled();
    expect(registered).toMatchObject({ deviceId: "d-new" });
    expect(s.mem.current()).toEqual(registered);
  });

  it("the relay's id reaches a tapped notification while the phone is still registering", async () => {
    const s = setup({ saved: { deviceId: "d-old", route: "relay" }, answers: registrationAnswers() });
    let end!: () => void;
    const registering = enablePushNotifications({ ...s.d, askPermission: () => new Promise((done) => (end = done)) });
    await vi.waitFor(() => expect(end).toBeDefined());
    expect(await relayServerOf(s.d.client, s.d.devices)).toBe(SERVER);
    end();
    await registering;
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
      tokenHash,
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
      tokenHash,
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

describe("ensurePushRegistration after the phone's sign-in or token changed", () => {
  const fresh: DeviceRegistration = {
    deviceId: "d-old",
    route: "relay",
    relayServer: SERVER,
    registeredAt: T0,
    expiresAt: T0 + RELAY_HANDLE_TTL_MS,
  };

  it("registers again, without asking, when the same person signed in again", async () => {
    const s = setup({ wanted: true, answers: registrationAnswers() });

    expect((await ensurePushRegistration(s.d))?.deviceId).toBe("d-new");
    expect(s.mem.current()?.deviceId).toBe("d-new");
    expect(s.d.askPermission).not.toHaveBeenCalled();
  });

  it("registers nothing where notifications were never on, or while the phone doesn't allow them", async () => {
    const never = setup({ answers: registrationAnswers() });
    expect(await ensurePushRegistration(never.d)).toBeNull();
    const blocked = setup({ wanted: true, permission: false, answers: registrationAnswers() });
    expect(await ensurePushRegistration(blocked.d)).toBeNull();
    expect([...never.calls, ...blocked.calls]).toEqual([]);
  });

  it("registers again when Google or Apple gave the phone a new token, before a push is lost", async () => {
    const s = setup({ answers: { ...registrationAnswers(), devices: { devices: [] } } });
    const first = await enablePushNotifications(s.d);
    s.d.client = fakeClient({
      ...registrationAnswers(),
      devices: activeDevice("d-new"),
      "device-register": { device_id: "d-newer" },
    }).client;

    expect(await ensurePushRegistration(s.d)).toEqual(first);
    expect(s.fetchMock).toHaveBeenCalledTimes(1);
    s.nativeToken.mockResolvedValue("another-token");
    expect((await ensurePushRegistration(s.d))?.deviceId).toBe("d-newer");
    expect(JSON.parse(String(s.fetchMock.mock.calls[1]?.[1]?.body))).toMatchObject({ token: "another-token" });
    expect(JSON.stringify(s.mem.current())).not.toContain("another-token");
  });

  it("keeps a good registration when the phone can't say its token now", async () => {
    const s = setup({ saved: { ...fresh, tokenHash: "00000000" }, answers: { devices: activeDevice("d-old") } });
    s.nativeToken.mockRejectedValue(new Error("SERVICE_NOT_AVAILABLE"));

    expect((await ensurePushRegistration(s.d))?.deviceId).toBe("d-old");
    expect(s.fetchMock).not.toHaveBeenCalled();
  });
});

describe("enablePushNotifications", () => {
  it("omits keys when a newer read takes back the offer before registration", async () => {
    let started!: () => void;
    const asked = new Promise<void>((done) => (started = done));
    let release!: () => void;
    const late = new Promise<void>((done) => (release = done));
    let first = true;
    const s = setup({
      answers: {
        version: async () => {
          if (!first) return { features: [] };
          first = false;
          started();
          await late;
          return { features: ["agent-keys"] };
        },
        "push-config": { providers: ["fcm"] },
        "device-register": { device_id: "d" },
      },
    });
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    heardFeatures(s.d.client, ["agent-keys"]);
    const enabling = enablePushNotifications(s.d);
    await asked;
    await readVersion(s.d.client);
    release();
    await enabling;
    expect({ body: bodyOf(s.calls, "device-register"), saved: s.mem.current()?.keys }).toEqual({
      body: { provider: "fcm", token: "native-token", name: "Pixel 9" },
      saved: undefined,
    });
  });

  it("omits keys when the source takes back its offer while the phone gets its token", async () => {
    let features = ["agent-keys"];
    const s = setup({
      answers: {
        version: () => ({ features }),
        "push-config": { providers: ["fcm"] },
        "device-register": { device_id: "d" },
      },
    });
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    heardFeatures(s.d.client, features);
    s.nativeToken.mockImplementationOnce(async () => {
      features = [];
      heardFeatures(s.d.client, features);
      return "native-token";
    });
    await enablePushNotifications(s.d);
    expect({ body: bodyOf(s.calls, "device-register"), saved: s.mem.current()?.keys }).toEqual({
      body: { provider: "fcm", token: "native-token", name: "Pixel 9" },
      saved: undefined,
    });
  });

  it("saves what it sent, also when the source takes keys back before it answers", async () => {
    const s = setup({
      answers: {
        version: { features: ["agent-keys"] },
        "push-config": { providers: ["fcm"] },
        "device-register": () => {
          heardFeatures(s.d.client, []);
          return { device_id: "d" };
        },
      },
    });
    Object.assign(s.d.client, { baseUrl: "https://cadenza.example.com" });
    heardFeatures(s.d.client, ["agent-keys"]);
    await enablePushNotifications(s.d);
    expect(bodyOf(s.calls, "device-register")).toHaveProperty("keys", true);
    expect(s.mem.current()).toHaveProperty("keys", true);
  });

  it("asks for permission and stores the relay handle's minted time and expiry", async () => {
    const s = setup({ answers: registrationAnswers(), handle: "manual-handle" });

    const out = await enablePushNotifications(s.d);

    expect(out).toEqual({
      deviceId: "d-new",
      route: "relay",
      relayServer: SERVER,
      registeredAt: T0,
      expiresAt: T0 + RELAY_HANDLE_TTL_MS,
      tokenHash,
    });
    expect(s.mem.set).toHaveBeenCalledWith(out);
    expect(s.d.askPermission).toHaveBeenCalledTimes(1);
    expect(bodyOf(s.calls, "device-register")).toEqual({
      provider: "relay",
      token: { handle: "manual-handle" },
      name: "Pixel 9",
    });
  });

  it("says that it shows requests for keys only to a source that offers keys now", async () => {
    const register = async (heard: string[] | undefined, now: unknown, baseUrl = "https://cadenza.example.com") => {
      const s = setup({ answers: { "push-config": CFG, "device-register": { device_id: "d-new" }, version: now } });
      Object.assign(s.d.client, { baseUrl });
      if (heard) heardFeatures(s.d.client, heard);
      await enablePushNotifications(s.d);
      return { body: bodyOf(s.calls, "device-register"), asked: s.calls.some((c) => c.name === "version") };
    };
    const on = { features: ["agent-keys"] };
    expect(await register(["agent-keys"], on)).toMatchObject({ body: { keys: true } });
    // Not named, never asked: the same calls and the same body as ever.
    for (const heard of [undefined, ["share"]]) {
      const { body, asked } = await register(heard, on);
      expect([asked, Object.keys(body as object)]).toEqual([false, ["provider", "token", "name"]]);
    }
    expect((await register(["agent-keys"], { features: [] })).body).not.toHaveProperty("keys");
    expect((await register(["agent-keys"], new Error("404"))).body).not.toHaveProperty("keys");
    expect((await register(["agent-keys"], on, "http://cadenza.example.com")).body).not.toHaveProperty("keys");
  });

  it("stores a native-token route without an expiry", async () => {
    const s = setup({ answers: { "push-config": { providers: ["expo"] }, "device-register": { device_id: "d-expo" } } });
    s.d.hasExpoProject = true;

    const out = await enablePushNotifications(s.d);

    expect(out).toEqual({ deviceId: "d-expo", route: "expo", registeredAt: T0, tokenHash });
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
