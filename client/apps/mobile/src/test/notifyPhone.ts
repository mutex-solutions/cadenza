// Two servers that answer about notifications from memory, and a phone that registers with them and pauses as the real
// one does. The test mocks "../native/notifications"; what the phone keeps is the real sourceStore.
import { jest } from "@jest/globals";
import { act } from "@testing-library/react-native";
import { ApiError, PlainError, type Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { NotAllowed } from "../lib/notifyAsk";
import type { DeviceRegistrations } from "../lib/pushRegistration";
import { createSourceStore } from "../lib/sourceStore";
import {
  disableNotifications,
  enableNotifications,
  ensureNotifications,
  onTestArrived,
  openPhoneSettings,
  pushProblem,
  systemLimit,
} from "../native/notifications";

export const DEFAULTS: NotificationSettings = {
  question: true,
  review: true,
  request: true,
  publish: true,
  shows: "who",
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

/** A server in memory: its settings, the phones it has, and its log. */
function aServer(id: string, settings: Partial<NotificationSettings> = {}) {
  const at = {
    settings: { ...DEFAULTS, ...settings },
    phones: new Set<string>(),
    log: [] as unknown[],
    push: { providers: ["relay"], relay_url: "https://push.mutex.solutions", relay_server: `relay-${id}` } as unknown,
    down: false,
    noTest: false,
    older: false,
  };
  const call = jest.fn(async (name: string, opts?: { body?: Partial<NotificationSettings>; params?: { id: string } }) => {
    if (at.down) throw new ApiError("offline", "Can't reach the server", 0);
    switch (name) {
      case "version":
        return at.older ? {} : { features: ["one-setting"] };
      case "devices":
        return { devices: [...at.phones].map((d) => ({ id: d, provider: "relay", name: "Pixel 9", created_at: 0, last_ok_at: 0 })) };
      case "device-remove":
        return void at.phones.delete(opts?.params?.id ?? "");
      case "notifications":
        return { items: at.log };
      case "push-config":
        return at.push;
      case "notification-settings-set":
      case "notification-settings-change": {
        const body = opts?.body ?? {};
        return (at.settings = { ...at.settings, ...body, quiet: { ...at.settings.quiet, ...body.quiet } });
      }
      case "notification-test":
        if (at.noTest) throw new PlainError("no device received the test notification");
        return {};
      default:
        return at.settings;
    }
  });
  return { at, client: { call } as unknown as Client, call };
}
export type NotifyServer = ReturnType<typeof aServer>;

export type NotifyPhone = ReturnType<typeof aNotifyPhone>;

export function aNotifyPhone() {
  const kept = new Map<string, string>();
  const store = createSourceStore({
    getItemAsync: async (k) => kept.get(k) ?? null,
    setItemAsync: async (k, v) => void kept.set(k, v),
    deleteItemAsync: async (k) => void kept.delete(k),
  });
  const home = aServer("home");
  const work = aServer("work");
  const heard = new Set<(server: string | undefined) => void>();
  /** What the phone's own settings do to notifications. */
  const limit: { now: Awaited<ReturnType<typeof systemLimit>> } = { now: null };
  let made = 0;
  const register = async (client: Client, ids: DeviceRegistrations) => {
    if (limit.now?.blocked) throw new NotAllowed(limit.now.why);
    const deviceId = `d${++made}`;
    // A server that is down fails here, before anything is written.
    await client.call("devices");
    (client === home.client ? home : work).at.phones.add(deviceId);
    await ids.set({ deviceId, route: "relay", relayServer: client === home.client ? "relay-home" : "relay-work" });
  };
  jest.mocked(enableNotifications).mockReset().mockImplementation(register);
  jest
    .mocked(disableNotifications)
    .mockReset()
    .mockImplementation(async (client, ids) => {
      const saved = await ids.get();
      if (saved) await client.call("device-remove", { params: { id: saved.deviceId } });
      await ids.clear();
    });
  jest
    .mocked(ensureNotifications)
    .mockReset()
    .mockImplementation(async (client, ids) => {
      const saved = await ids.get();
      if (await ids.paused()) {
        if (!saved) return;
        await client.call("device-remove", { params: { id: saved.deviceId } });
        return ids.pause();
      }
      if (saved || (await ids.wanted())) await register(client, ids);
    });
  jest.mocked(onTestArrived).mockImplementation((f) => {
    heard.add(f);
    return () => void heard.delete(f);
  });
  jest.mocked(openPhoneSettings).mockReset().mockResolvedValue(undefined);
  jest.mocked(pushProblem).mockReset().mockResolvedValue(null);
  jest.mocked(systemLimit).mockImplementation(async () => limit.now);
  const arrive = (server: string) => act(async () => [...heard].forEach((f) => f(server)));
  return { store, home, work, limit, arrive };
}
