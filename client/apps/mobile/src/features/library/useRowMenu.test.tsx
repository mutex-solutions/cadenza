import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { calmLibrary, NOW, session } from "../../test/calmLibrary";

jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));

// Three days after its last news a session goes under "Older sessions".
beforeEach(() => void jest.useFakeTimers({ now: NOW }));
afterEach(() => void jest.useRealTimers());

async function pick(name: RegExp) {
  await fireEvent(screen.getByTestId("row-s1-1"), "longPress");
  await fireEvent.press(screen.getByRole("menuitem", { name }));
  await act(async () => undefined);
}

describe("Star in a row's menu", () => {
  it("says what it did, so a screen reader hears it", async () => {
    const { toast } = await calmLibrary(session("s1", 2));
    await pick(/^Star,/);
    expect(toast.mock.calls).toEqual([["Starred"]]);
    await pick(/^Unstar,/);
    expect(toast).toHaveBeenLastCalledWith("Unstarred");
  });
  it("says that it did not work when the server refuses", async () => {
    const { toast, server } = await calmLibrary(session("s1", 2));
    const call = server.client.call.bind(server.client) as (name: string, o?: object) => Promise<unknown>;
    (server.client as { call: unknown }).call = async (name: string, o?: object) => {
      if (name === "star") throw new ApiError("internal", "Broken", 500);
      return call(name, o);
    };
    await pick(/^Star,/);
    expect(toast.mock.calls).toEqual([["Couldn't change the star. Try again."]]);
  });
  it("says that it may have worked when no answer came, not to try again", async () => {
    const { toast, server } = await calmLibrary(session("s1", 2));
    const call = server.client.call.bind(server.client) as (name: string, o?: object) => Promise<unknown>;
    const lost = "The server didn't respond, so this may have gone through. Check before you try again.";
    (server.client as { call: unknown }).call = async (name: string, o?: object) => {
      if (name === "star") throw new ApiError("offline", lost, 0);
      return call(name, o);
    };
    await pick(/^Star,/);
    expect(toast.mock.calls).toEqual([[lost]]);
  });
  it("says nothing for a star you took back before its answer came", async () => {
    const { toast, server } = await calmLibrary(session("s1", 2));
    const call = server.client.call.bind(server.client) as (name: string, o?: object) => Promise<unknown>;
    let answer = () => {};
    const held = new Promise<void>((go) => (answer = go));
    (server.client as { call: unknown }).call = async (name: string, o?: object) => {
      if (name === "star") await held;
      return call(name, o);
    };
    await pick(/^Star,/);
    await pick(/^Unstar,/);
    await act(async () => answer());
    expect(toast.mock.calls).toEqual([["Unstarred"]]);
  });
});
