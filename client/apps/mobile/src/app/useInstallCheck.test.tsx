import { describe, expect, it, jest } from "@jest/globals";
import { Text } from "../ui/Text";
import { render, screen } from "@testing-library/react-native";
import type { InstallMarker } from "../lib/freshInstall";
import type { SecureStoreLike } from "../lib/session";
import { STORE_KEYS } from "../lib/storeKeys";
import { useInstallCheck } from "./useInstallCheck";

function memStore(initial: Record<string, string>) {
  const data = new Map(Object.entries(initial));
  const store: SecureStoreLike = {
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => void data.set(k, v),
    deleteItemAsync: async (k) => void data.delete(k),
  };
  return { store, data };
}

function Probe(props: { store: SecureStoreLike; marker: InstallMarker }) {
  const ready = useInstallCheck(props.store, props.marker);
  return ready ? <Text>app</Text> : null;
}

const OLD = { [STORE_KEYS.sources]: JSON.stringify([{ id: "home", name: "Home", url: "http://home.lan", addedAt: 1 }]) };

describe("useInstallCheck", () => {
  it("shows the app only after a fresh install's old sign-ins are gone", async () => {
    const { store, data } = memStore(OLD);
    const marker: InstallMarker = { has: async () => false, set: jest.fn(async () => undefined) };
    await render(<Probe store={store} marker={marker} />);
    expect(await screen.findByText("app")).toBeTruthy();
    expect(data.has(STORE_KEYS.sources)).toBe(false);
    expect(marker.set).toHaveBeenCalled();
  });

  it("keeps the sources on an update", async () => {
    const { store, data } = memStore(OLD);
    await render(<Probe store={store} marker={{ has: async () => true, set: async () => undefined }} />);
    expect(await screen.findByText("app")).toBeTruthy();
    expect(data.has(STORE_KEYS.sources)).toBe(true);
  });

  it("tries again before the app opens when the phone refuses a delete once", async () => {
    const { store, data } = memStore(OLD);
    let refused = false;
    const once: SecureStoreLike = {
      ...store,
      deleteItemAsync: async (k) => {
        if (!refused) {
          refused = true;
          throw new Error("locked");
        }
        return store.deleteItemAsync(k);
      },
    };
    const set = jest.fn(async () => undefined);
    await render(<Probe store={once} marker={{ has: async () => false, set }} />);
    expect(await screen.findByText("app")).toBeTruthy();
    expect(data.has(STORE_KEYS.sources)).toBe(false);
    expect(set).toHaveBeenCalledTimes(1);
  });

  it("still opens the app when the wipe fails", async () => {
    const warn = jest.spyOn(console, "warn").mockImplementation(() => undefined);
    const store = { ...memStore(OLD).store, deleteItemAsync: async () => Promise.reject(new Error("locked")) };
    await render(<Probe store={store} marker={{ has: async () => false, set: async () => undefined }} />);
    expect(await screen.findByText("app")).toBeTruthy();
    expect(warn).toHaveBeenCalled();
    warn.mockRestore();
  });
});
