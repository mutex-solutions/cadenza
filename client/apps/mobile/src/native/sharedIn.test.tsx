import { beforeEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import { CACHE, sharedFilesOn, sharedFolder } from "../test/sharedFolder";

const mockNative = {
  take: jest.fn<() => Promise<object | null>>(),
  heard: undefined as (() => void) | undefined,
};
jest.mock("../../modules/cadenza-share", () => ({
  nativeShare: {
    take: () => {
      mockCalls.push("take");
      return mockNative.take();
    },
    addListener: (_event: string, f: () => void) => {
      mockNative.heard = f;
      return { remove: () => (mockNative.heard = undefined) };
    },
  },
}));
const mockCalls: string[] = [];

const mockIOS = jest.fn(() => ({ hasShareIntent: false, shareIntent: {}, resetShareIntent: jest.fn(), error: null as string | null }));
jest.mock("expo-share-intent", () => ({ useShareIntent: () => mockIOS() }));

/** The hook as each system gets it: it is chosen when the module loads. */
function hookOn(os: "android" | "ios", files = sharedFilesOn(os)) {
  let hook: typeof import("./sharedIn").useSharedIn | undefined;
  jest.isolateModules(() => {
    jest.doMock("./sharedFiles", () => ({ sharedFiles: files }));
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
  mockCalls.length = 0;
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

it("Android: what uploads still need is made new before the phone clears old shares, which it does as it takes one", async () => {
  const files = sharedFilesOn("android");
  jest.spyOn(files, "keepFresh").mockImplementation(() => {
    mockCalls.push("keepFresh");
    return true;
  });
  const useSharedIn = hookOn("android", files);
  await renderHook(() => useSharedIn());
  await act(async () => mockNative.heard?.());
  expect(mockCalls).toEqual(["keepFresh", "take", "keepFresh", "take"]);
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

it.each(["ready", "no room", "cannot list"])("Android: protects a held PDF after 25 hours when a link arrives (%s)", async (condition) => {
  const files = sharedFilesOn("android");
  const useSharedIn = hookOn("android", files);
  const h = await renderHook(() => useSharedIn());
  const dir = `${CACHE}/shared-in/0f8fad5b-d9cb-469f-a165-708677289501`;
  const pdf = `${dir}/0`;
  sharedFolder.reset(pdf);
  const release = files.hold([{ uri: `file://${pdf}`, name: "Plan.pdf", type: "application/pdf" }]);
  let hoursOld = 25;
  sharedFolder.onList = () => {
    if (condition === "cannot list") throw new Error(condition);
  };
  sharedFolder.onCreate = (path) => {
    if (condition === "no room") throw new Error(condition);
    if (path === `${dir}/kept`) hoursOld = 0;
  };
  const link = { type: "text/plain", text: "https://example.test/", files: [] };
  mockNative.take.mockImplementationOnce(async () => {
    // Android clears old folders even for a share with no files.
    if (hoursOld > 24) sharedFolder.files.delete(pdf);
    return link;
  });
  await act(async () => mockNative.heard?.());
  expect(sharedFolder.files).toEqual(new Set([pdf]));
  expect(h.result.current.shared).toEqual(condition === "ready" ? link : null);
  await act(async () => release());
  expect(h.result.current.shared).toEqual(link);
  expect(mockNative.take).toHaveBeenCalledTimes(2);
});
