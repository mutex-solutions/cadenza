import { beforeEach, expect, it, vi } from "vitest";

const loaded = vi.fn();
beforeEach(() => {
  vi.resetModules();
  loaded.mockClear();
  vi.doMock("./ArtifactPage.tsx", () => {
    loaded();
    return { default: () => null };
  });
});

async function fetchWith(connection: object | undefined) {
  vi.stubGlobal("navigator", { connection });
  const { fetchArtifactPage } = await import("./routes.tsx");
  fetchArtifactPage();
  await vi.dynamicImportSettled();
  vi.unstubAllGlobals();
}

it.each([
  ["a browser that says nothing of the connection", undefined],
  ["a fast connection", { saveData: false, effectiveType: "4g" }],
  ["a slow 4G connection", { saveData: false, effectiveType: "3g" }],
])("on %s the artifact page is fetched before somebody opens it", async (_, connection) => {
  await fetchWith(connection);
  expect(loaded).toHaveBeenCalledTimes(1);
});

it.each([
  ["who saves data", { saveData: true, effectiveType: "4g" }],
  ["with the slowest connection", { effectiveType: "slow-2g" }],
])("somebody %s gets it only when they open an artifact", async (_, connection) => {
  await fetchWith(connection);
  expect(loaded).not.toHaveBeenCalled();
});

it("when the rows came late it doesn't wait behind the parts that load already", async () => {
  vi.useFakeTimers();
  const { firstScreenShows, loadBehind } = await import("../../app/firstScreen.ts");
  firstScreenShows();
  await vi.advanceTimersByTimeAsync(200);
  const never = new Promise<void>(() => {});
  for (let i = 0; i < 3; i++) void loadBehind(() => never, never);
  vi.useRealTimers();
  await fetchWith(undefined);
  expect(loaded).toHaveBeenCalledTimes(1);
});
