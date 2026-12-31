import { expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { choosing, notificationsWait, onSettingsSaved, settledSettings } from "./choices.ts";
import { DEFAULT_NOTIFICATION_SETTINGS as D } from "./preferences.ts";

function server() {
  const call = vi.fn(async () => D);
  const client = { call } as unknown as Client;
  const heard = vi.fn();
  const off = onSettingsSaved(client, heard);
  return { call, client, heard, off };
}

it.each([true, false])("a failed last choice leaves earlier saves for the next round (saved first: %s)", async (first) => {
  const { call, client, heard } = server();
  let save!: (s: NotificationSettings) => void;
  let fail!: (e: Error) => void;
  const saved = new Promise<NotificationSettings>((r) => (save = r));
  const failed = new Promise<NotificationSettings>((_, r) => (fail = r));
  void choosing(client, saved);
  const refused = choosing(client, failed).catch(() => undefined);
  if (first) save(D);
  fail(new Error("offline"));
  await refused;
  expect(notificationsWait(client)).toBe(false);
  save(D);
  expect(await settledSettings(client)).toBe(D);
  expect(call).toHaveBeenCalledOnce();
  expect(heard).not.toHaveBeenCalled();
});

it("tells only those still listening who were there for the choice", async () => {
  const { client, heard, off } = server();
  const still = vi.fn();
  onSettingsSaved(client, still);
  void choosing(client, Promise.resolve(D));
  const saved = choosing(client, Promise.resolve(D));
  off();
  const next = vi.fn();
  onSettingsSaved(client, next);
  await saved;
  expect(still).toHaveBeenCalledOnce();
  expect(heard).not.toHaveBeenCalled();
  expect(next).not.toHaveBeenCalled();
});
