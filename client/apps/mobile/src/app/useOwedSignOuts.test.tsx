import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, render, waitFor } from "@testing-library/react-native";
import { AppState } from "react-native";
import { oweSignOut } from "../lib/owedSignOuts";
import { createSourceStore, type SourceStore } from "../lib/sourceStore";
import { Text } from "../ui/Text";
import { useOwedSignOuts } from "./useOwedSignOuts";

const LOGOUT = "https://home.example/api/v1/auth/logout";

function Probe(props: { store: SourceStore; signedIn: string }) {
  useOwedSignOuts(props.store, props.signedIn);
  return <Text>ready</Text>;
}

function phone(): SourceStore {
  const data = new Map<string, string>();
  return createSourceStore({
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => void data.set(k, v),
    deleteItemAsync: async (k) => void data.delete(k),
  });
}

let listeners: ((state: string) => void)[] = [];
let online = false;
let calls = 0;

beforeEach(() => {
  listeners = [];
  online = false;
  calls = 0;
  jest.spyOn(AppState, "addEventListener").mockImplementation((_type, handler) => {
    listeners.push(handler as (state: string) => void);
    return { remove: jest.fn() } as unknown as ReturnType<typeof AppState.addEventListener>;
  });
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url) => {
    if (url === LOGOUT) calls++;
    if (url === LOGOUT && online) return new Response(null, { status: 204 });
    throw new TypeError("no network");
  });
});

afterEach(() => {
  jest.restoreAllMocks();
});

it("ends an owed sign-out when the app comes back with a connection", async () => {
  const store = phone();
  await oweSignOut(store, "https://home.example", { kind: "password", token: "home-token" }, Date.now());
  await render(<Probe store={store} signedIn="" />);
  await waitFor(() => expect(calls).toBe(1));
  expect(await store.owedSignOuts()).toHaveLength(1);

  online = true;
  await act(async () => listeners.forEach((f) => f("background")));
  expect(calls).toBe(1);
  await act(async () => listeners.forEach((f) => f("active")));
  await waitFor(async () => expect(await store.owedSignOuts()).toEqual([]));
  expect(globalThis.fetch).toHaveBeenLastCalledWith(
    LOGOUT,
    expect.objectContaining({ method: "POST", headers: expect.objectContaining({ Authorization: "Bearer home-token" }) }),
  );
});

it("ends an owed sign-out when someone signs in", async () => {
  const store = phone();
  await oweSignOut(store, "https://home.example", { kind: "password", token: "home-token" }, Date.now());
  const { rerender } = await render(<Probe store={store} signedIn="" />);
  await waitFor(() => expect(calls).toBe(1));
  online = true;
  await rerender(<Probe store={store} signedIn="home.example" />);
  await waitFor(async () => expect(await store.owedSignOuts()).toEqual([]));
});
