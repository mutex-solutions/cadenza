import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { ASK_AGAIN, placeOfSource, startPlace } from "../lib/newPlace";
import { forgetPlace, placeAnswered, savedPlace, savePlace } from "./newPlace";
import { secureStore } from "./secureStore";

const mockData: Record<string, string> = {};
jest.mock("./secureStore", () => ({
  secureStore: {
    getItemAsync: jest.fn(async (k: string) => mockData[k] ?? null),
    setItemAsync: jest.fn(async (k: string, v: string) => void (mockData[k] = v)),
    deleteItemAsync: jest.fn(async (k: string) => void delete mockData[k]),
  },
}));

beforeEach(() => {
  for (const k of Object.keys(mockData)) delete mockData[k];
});

describe("the place for new notes and uploads", () => {
  it("is kept until that source is removed or the phone is to ask every time", async () => {
    expect(await savedPlace()).toBe("");
    await savePlace(placeOfSource("work.example"));
    await forgetPlace("home.example");
    expect(await savedPlace()).toBe(placeOfSource("work.example"));
    await forgetPlace("work.example");
    expect(await savedPlace()).toBe(ASK_AGAIN);
    await savePlace(placeOfSource("work.example"));
    await savePlace("");
    expect(mockData).toEqual({});
  });

  it("is asked for once after its source was removed, even with one source left", async () => {
    const left = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
    const now = async () => startPlace({ list: [left], conns: { [left.id]: { signedIn: true } } }, await savedPlace());
    await savePlace(placeOfSource("work.example"));
    await forgetPlace("work.example");
    expect(await now()).toBeUndefined();
    await placeAnswered(left.id, false);
    expect(await now()).toBe(left.id);
    expect(mockData).toEqual({});
  });

  it("changes with an answer only when that is to be kept", async () => {
    await savePlace(placeOfSource("work.example"));
    await placeAnswered("home.example", false);
    expect(await savedPlace()).toBe(placeOfSource("work.example"));
    await placeAnswered("home.example", true);
    expect(await savedPlace()).toBe(placeOfSource("home.example"));
  });

  it("is asked for when the store can't be read", async () => {
    jest.mocked(secureStore.getItemAsync).mockRejectedValueOnce(new Error("locked"));
    expect(await savedPlace()).toBe("");
  });
});
