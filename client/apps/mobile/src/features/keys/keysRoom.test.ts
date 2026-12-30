import { expect, it, vi } from "vitest";
import { KeysRoom } from "./keysRoom";

vi.mock("../../native/secureStore", () => ({ secureStore: {} }));

function phone(kept: Record<string, string> = {}) {
  const data = new Map(Object.entries(kept));
  const store = {
    getItemAsync: async (key: string) => data.get(key) ?? null,
    setItemAsync: async (key: string, value: string) => void data.set(key, value),
    deleteItemAsync: async (key: string) => void data.delete(key),
  };
  return { data, rooms: new KeysRoom(store) };
}
const KEY = "cadenza.library.keys-room.home";

it("the room of each source is there after the next start of the app, until no key of it is in use", async () => {
  const { data, rooms } = phone({ [KEY]: "150" });
  const told = vi.fn();
  rooms.subscribe(told);
  expect(rooms.of("home")).toBe(0);
  await rooms.load("home");
  expect([rooms.of("home"), rooms.of("work"), told.mock.calls.length]).toEqual([150, 0, 1]);
  await rooms.keep("home", 0);
  expect([rooms.of("home"), data.size]).toEqual([0, 0]);
});

it("what was measured while the phone still read stays", async () => {
  const { rooms } = phone({ [KEY]: "150" });
  const read = rooms.load("home");
  await rooms.keep("home", 90);
  await read;
  expect(rooms.of("home")).toBe(90);
});

it("what the phone can't read or never kept takes no room", async () => {
  const { rooms } = phone({ [KEY]: "tall" });
  await rooms.load("home");
  expect(rooms.of("home")).toBe(0);
});
