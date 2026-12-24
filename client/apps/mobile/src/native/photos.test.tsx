import { afterEach, expect, it, jest } from "@jest/globals";
import { photoDeps } from "./photos";

jest.mock("expo-image-picker", () => ({}));
jest.mock("expo-image-manipulator", () => ({}));

const real = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = real;
});
const answer = (ok: boolean, size: number) => {
  globalThis.fetch = (async () => ({ ok, blob: async () => ({ size }) })) as unknown as typeof fetch;
};

it("reads a file on the phone", async () => {
  answer(true, 64);
  expect((await photoDeps.readBlob("file:///a")).size).toBe(64);
});

it.each([
  ["missing: the answer's error text is not the file", false, 14],
  ["empty", true, 0],
])("refuses a file that is %s", async (_why, ok, size) => {
  answer(ok, size);
  await expect(photoDeps.readBlob("file:///a")).rejects.toThrow(/couldn't be read, so it wasn't added/);
});
