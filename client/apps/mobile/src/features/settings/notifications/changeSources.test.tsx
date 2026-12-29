import { expect, it, jest } from "@jest/globals";
import type { Client } from "@cadenza/app-transport";
import type { SourceConn } from "../../../app/connections";
import { NotAllowed } from "../../../lib/notifyAsk";
import { enableNotifications } from "../../../native/notifications";
import { aNotifyPhone } from "../../../test/notifyPhone";
import { allowAll } from "./changeSources";

jest.mock("../../../native/notifications", () => ({
  askPermission: jest.fn(),
  enableNotifications: jest.fn(),
  disableNotifications: jest.fn(),
  ensureNotifications: jest.fn(),
  onTestArrived: jest.fn(),
  openPhoneSettings: jest.fn(),
  pushProblem: jest.fn(),
  systemLimit: jest.fn(),
}));

it("takes back what it registered when notifications can't be allowed after all, also what was still under way", async () => {
  const { store, home, work } = aNotifyPhone();
  const refusing = { call: jest.fn() } as unknown as Client;
  const conn = (id: string, client: Client) => ({ source: { id }, client }) as unknown as SourceConn;
  const conns = [conn("home", home.client), conn("work", work.client), conn("third", refusing)];
  await store.setNotificationsOff(true);
  for (const c of conns) await store.pauseDevice(c.source.id);

  const register = jest.mocked(enableNotifications).getMockImplementation()!;
  let goOn = () => {};
  const slow = new Promise<void>((done) => (goOn = done));
  let arrived: Promise<void> | undefined;
  jest.mocked(enableNotifications).mockImplementation(async (client, ids) => {
    if (client === refusing) throw new NotAllowed("Blocked by iOS");
    if (client !== work.client) return register(client, ids);
    return (arrived = slow.then(() => register(client, ids)));
  });
  // The slow one arrives well after the refusal has turned notifications off again.
  const setOff = store.setNotificationsOff;
  jest.spyOn(store, "setNotificationsOff").mockImplementation(async (off) => {
    await setOff(off);
    if (off) setImmediate(goOn);
  });

  await expect(allowAll({ store, failed: new Map(), patch: () => undefined }, conns, true, false)).rejects.toThrow(NotAllowed);
  await arrived;
  expect(jest.mocked(enableNotifications)).toHaveBeenCalledTimes(3);
  expect(await store.notificationsOff()).toBe(true);
  expect([home.at.phones.size, work.at.phones.size]).toEqual([0, 0]);
  // Each keeps its own choice for the next time.
  for (const c of conns) expect((await store.notifyKept(c.source.id)).record).toBe("wanted");
});
