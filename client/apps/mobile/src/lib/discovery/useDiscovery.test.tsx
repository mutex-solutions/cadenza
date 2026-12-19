import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { Text } from "../../ui/Text";
import type { DiscoveryNative } from "./discover";
import { useDiscovery } from "./useDiscovery";

function fakeNative() {
  const listeners = new Map<string, (payload: unknown) => void>();
  const removes: jest.Mock[] = [];
  const start = jest.fn();
  const stop = jest.fn();
  const addListener = jest.fn((event: "onAnnounce" | "onError", next: (payload: unknown) => void) => {
    listeners.set(event, next);
    const remove = jest.fn(() => {
      if (listeners.get(event) === next) listeners.delete(event);
    });
    removes.push(remove);
    return { remove };
  });
  const native: DiscoveryNative = { start, stop, addListener };
  return {
    native,
    start,
    stop,
    addListener,
    removes,
    emit(raw: unknown) {
      listeners.get("onAnnounce")?.(raw);
    },
    emitError(error: unknown) {
      listeners.get("onError")?.(error);
    },
    listenerCount() {
      return listeners.size;
    },
  };
}

function Probe(props: { native: DiscoveryNative | null; active: boolean }) {
  const { servers, failed } = useDiscovery(props.native, props.active);
  return (
    <>
      <Text testID="servers">{servers.map((s) => `${s.serverId}:${s.mode}`).join(",")}</Text>
      <Text testID="failed">{failed ? "failed" : "ok"}</Text>
    </>
  );
}

const ANNOUNCE = {
  cadenza: 1,
  type: "announce",
  server_id: "home",
  name: "Home server",
  mode: "local",
  url: "http://192.168.1.5:7380",
  version: "0.2.4",
};

beforeEach(() => {
  jest.useFakeTimers();
});

afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

describe("useDiscovery", () => {
  it("starts while active, shows announces, and stops on unmount or when inactive", async () => {
    const fake = fakeNative();
    const { rerender, unmount } = await render(<Probe native={fake.native} active />);
    expect(fake.start).toHaveBeenCalledTimes(1);
    expect(fake.listenerCount()).toBe(2);

    await act(async () => {
      fake.emit(ANNOUNCE);
    });
    expect(screen.getByTestId("servers").props.children).toBe("home:local");

    await act(async () => {
      fake.emit({ ...ANNOUNCE, cadenza: 2 });
    });
    expect(screen.getByTestId("servers").props.children).toBe("home:local");

    await act(async () => {
      rerender(<Probe native={fake.native} active={false} />);
    });
    expect(fake.stop).toHaveBeenCalledTimes(1);
    expect(fake.listenerCount()).toBe(0);
    expect(screen.getByTestId("servers").props.children).toBe("");
    expect(screen.getByTestId("failed").props.children).toBe("ok");

    await act(async () => {
      rerender(<Probe native={fake.native} active />);
    });
    expect(fake.start).toHaveBeenCalledTimes(2);
    expect(fake.listenerCount()).toBe(2);

    await act(async () => {
      unmount();
    });
    expect(fake.stop).toHaveBeenCalledTimes(2);
    expect(fake.listenerCount()).toBe(0);
    expect(fake.removes).toHaveLength(4);
    expect(fake.removes.every((remove) => remove.mock.calls.length === 1)).toBe(true);
  });

  it("reports failed when the native module emits an error, and resets on deactivation", async () => {
    const warn = jest.spyOn(console, "warn").mockImplementation(() => undefined);
    const fake = fakeNative();
    const { rerender } = await render(<Probe native={fake.native} active />);
    expect(screen.getByTestId("failed").props.children).toBe("ok");

    await act(async () => {
      fake.emitError({ message: "multicast entitlement missing" });
    });
    expect(screen.getByTestId("failed").props.children).toBe("failed");
    expect(warn).toHaveBeenCalledWith("LAN discovery failed", { message: "multicast entitlement missing" });

    await act(async () => {
      rerender(<Probe native={fake.native} active={false} />);
    });
    expect(screen.getByTestId("failed").props.children).toBe("ok");
  });

  it("does not start the native module while inactive or without a native module", async () => {
    const fake = fakeNative();
    const first = await render(<Probe native={fake.native} active={false} />);
    expect(fake.start).not.toHaveBeenCalled();
    expect(fake.addListener).not.toHaveBeenCalled();
    first.unmount();

    await render(<Probe native={null} active />);
    expect(screen.getByTestId("servers").props.children).toBe("");
    expect(screen.getByTestId("failed").props.children).toBe("ok");
  });
});
