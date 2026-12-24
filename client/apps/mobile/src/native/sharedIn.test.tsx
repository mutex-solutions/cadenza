import { beforeEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";

const mockNative = {
  take: jest.fn<() => Promise<object | null>>(),
  heard: undefined as (() => void) | undefined,
};
jest.mock("../../modules/cadenza-share", () => ({
  nativeShare: {
    take: () => mockNative.take(),
    addListener: (_event: string, f: () => void) => {
      mockNative.heard = f;
      return { remove: () => (mockNative.heard = undefined) };
    },
  },
}));
const mockIOS = jest.fn(() => ({ hasShareIntent: false, shareIntent: {}, resetShareIntent: jest.fn(), error: null as string | null }));
jest.mock("expo-share-intent", () => ({ useShareIntent: () => mockIOS() }));

/** The hook as each system gets it: it is chosen when the module loads. */
function hookOn(os: "android" | "ios") {
  let hook: typeof import("./sharedIn").useSharedIn | undefined;
  jest.isolateModules(() => {
    jest.doMock("react", () => react);
    jest.doMock("react-native", () => ({ Platform: { OS: os } }));
    hook = jest.requireActual<typeof import("./sharedIn")>("./sharedIn").useSharedIn;
  });
  if (!hook) throw new Error("not loaded");
  return hook;
}
const react = jest.requireActual<typeof import("react")>("react");

const file = { path: "/cache/0", fileName: "Kế hoạch.txt", mimeType: "text/plain", size: 3, unreadable: false };
const share = { type: "text/plain", text: null, files: [file] };

beforeEach(() => {
  mockNative.take.mockReset();
  mockNative.take.mockResolvedValue(null);
});

it("Android: takes the share that started the app, and each later one, once", async () => {
  const useSharedIn = hookOn("android");
  mockNative.take.mockResolvedValueOnce(share);
  const h = await renderHook(() => useSharedIn());
  await waitFor(() => expect(h.result.current.shared).toEqual(share));
  await act(async () => h.result.current.reset());
  expect(h.result.current.shared).toBeNull();
  mockNative.take.mockResolvedValueOnce({ ...share, text: "again" });
  await act(async () => mockNative.heard?.());
  expect(h.result.current.shared).toEqual({ ...share, text: "again" });
  await h.unmount();
  expect(mockNative.heard).toBeUndefined();
});

it("Android: says when a share couldn't be read at all", async () => {
  const useSharedIn = hookOn("android");
  mockNative.take.mockRejectedValueOnce(new Error("no context"));
  const h = await renderHook(() => useSharedIn());
  await waitFor(() => expect(h.result.current.failed).toBe(true));
});

it("iOS: gives what the share extension handed over", async () => {
  const useSharedIn = hookOn("ios");
  mockIOS.mockReturnValueOnce({ hasShareIntent: true, shareIntent: share, resetShareIntent: jest.fn(), error: null });
  const h = await renderHook(() => useSharedIn());
  expect(h.result.current).toMatchObject({ shared: share, failed: false });
  expect(mockNative.take).not.toHaveBeenCalled();
});
