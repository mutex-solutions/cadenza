import { beforeEach, expect, it, jest } from "@jest/globals";

const mockRanBefore = jest.fn<() => boolean>();
const mockGet = jest.fn(async (_key: string) => null);
jest.mock("../native/installMarker", () => ({ ranBefore: () => mockRanBefore() }));
jest.mock("../native/secureStore", () => ({
  secureStore: { getItemAsync: (k: string) => mockGet(k), setItemAsync: async () => undefined, deleteItemAsync: async () => undefined },
}));

beforeEach(() => {
  jest.resetModules();
  mockGet.mockClear();
});

/** Loads the module, which is what starts it. The rest of the app's code would load now: nothing asynchronous has run. */
function start() {
  // eslint-disable-next-line @typescript-eslint/no-require-imports -- the module reads when it is loaded
  require("./readAhead");
}

it("asks the phone for the sources at once, while the app's code still loads", () => {
  mockRanBefore.mockReturnValue(true);
  start();
  expect(mockGet.mock.calls.map(([k]) => k)).toEqual(["cadenza.sources", "cadenza.tokens-local"]);
});

it("reads nothing on a fresh install, before what an earlier one left is cleared", () => {
  mockRanBefore.mockReturnValue(false);
  start();
  expect(mockGet).not.toHaveBeenCalled();
});
