import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { Text } from "react-native";
import type { DiscoveryNative } from "./discover";
import { useDiscovery } from "./useDiscovery";

function fakeNative() {
  let listener: ((raw: unknown) => void) | null = null;
  const remove = jest.fn(() => {
    listener = null;
  });
  const start = jest.fn();
  const stop = jest.fn();
  const addListener = jest.fn((_event: "onAnnounce", next: (raw: unknown) => void) => {
    listener = next;
    return { remove };
  });
  const native: DiscoveryNative = { start, stop, addListener };
  return {
    native,
    start,
    stop,
    addListener,
    remove,
    emit(raw: unknown) {
      listener?.(raw);
    },
    listenerCount() {
      return listener ? 1 : 0;
    },
  };
}

function Probe(props: { native: DiscoveryNative | null; active: boolean }) {
  const servers = useDiscovery(props.native, props.active);
  return <Text testID="servers">{servers.map((s) => `${s.serverId}:${s.mode}`).join(",")}</Text>;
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
});

describe("useDiscovery", () => {
  it("starts while active, shows announces, and stops on unmount or when inactive", async () => {
    const fake = fakeNative();
    const { rerender, unmount } = await render(<Probe native={fake.native} active />);
    expect(fake.start).toHaveBeenCalledTimes(1);
    expect(fake.listenerCount()).toBe(1);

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

    await act(async () => {
      rerender(<Probe native={fake.native} active />);
    });
    expect(fake.start).toHaveBeenCalledTimes(2);
    expect(fake.listenerCount()).toBe(1);

    await act(async () => {
      unmount();
    });
    expect(fake.stop).toHaveBeenCalledTimes(2);
    expect(fake.listenerCount()).toBe(0);
  });

  it("does not start the native module while inactive or without a native module", async () => {
    const fake = fakeNative();
    const first = await render(<Probe native={fake.native} active={false} />);
    expect(fake.start).not.toHaveBeenCalled();
    expect(fake.addListener).not.toHaveBeenCalled();
    first.unmount();

    await render(<Probe native={null} active />);
    expect(screen.getByTestId("servers").props.children).toBe("");
  });
});
