// What a pull says when another request overtakes it.
import { describe, expect, it, jest } from "@jest/globals";
import { act, screen, within } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { EMPTY_FILTER } from "@cadenza/app-state";
import { calmLibrary, session } from "../../test/calmLibrary";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));

/** The library with a server whose answers wait until they are let go: `end` fails to reach it. */
async function slow() {
  const s = await calmLibrary(session("s1", 2));
  const waiting: { answer: () => void; fail: (e: unknown) => void }[] = [];
  const call = s.server.client.call.bind(s.server.client) as (name: string, o?: object) => Promise<unknown>;
  (s.server.client as { call: unknown }).call = (name: string, o?: object) =>
    name === "library"
      ? new Promise((yes, fail) => waiting.push({ answer: () => yes(call(name, o)), fail }))
      : Promise.resolve({ machines: [] });
  const end = (n: number) =>
    act(async () => {
      waiting[n]?.fail(new ApiError("offline", "Can't reach", 0));
      await new Promise((r) => setTimeout(r, 20));
    });
  return { ...s, end, waiting };
}

describe("a pull the server never answers", () => {
  it("is not Up to date when you searched meanwhile", async () => {
    const s = await slow();
    await act(async () => void s.store.refresh());
    expect(screen.getByText("Checking…")).toBeTruthy();
    await act(async () => void s.store.setFilter({ ...EMPTY_FILTER, q: "s1" }));
    expect(s.waiting.length).toBe(2);
    await s.end(0);
    expect(screen.queryByText("Up to date")).toBeNull();
  });
  it("is not Up to date when the change feed asked meanwhile", async () => {
    const s = await slow();
    await act(async () => void s.store.refresh());
    await act(async () => void s.store.reload("home"));
    expect(s.waiting.length).toBe(2);
    await s.end(0);
    expect(screen.queryByText("Up to date")).toBeNull();
  });
  it("says it can't reach the source when nothing else asked", async () => {
    const s = await slow();
    await act(async () => void s.store.refresh());
    await s.end(0);
    expect(screen.queryByText("Up to date")).toBeNull();
    expect(within(screen.getByTestId("library-head")).getByText("Can't reach Home.")).toBeTruthy();
  });
});

it("a pull the server answered is Up to date, also when the change feed asked meanwhile", async () => {
  const s = await slow();
  await act(async () => void s.store.refresh());
  await act(async () => void s.store.reload("home"));
  await act(async () => {
    s.waiting[0]?.answer();
    await new Promise((r) => setTimeout(r, 20));
  });
  expect(screen.getByText("Up to date")).toBeTruthy();
});
