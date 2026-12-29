// The files of the artifact page come early for whoever opened the library, also when its rows took long.
import { act, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { afterFirstScreen, firstScreenShows, forgetFirstScreen } from "../../app/firstScreen.ts";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import { fetchArtifactPage } from "../artifact/routes.tsx";
import LibraryPage from "./LibraryPage.tsx";

vi.mock("../artifact/routes.tsx", async (real) => ({ ...(await real<object>()), fetchArtifactPage: vi.fn() }));

beforeEach(() => {
  history.replaceState(null, "", "/");
  forgetFirstScreen();
  vi.mocked(fetchArtifactPage).mockClear();
  vi.useFakeTimers();
});
afterEach(() => vi.useRealTimers());

/** Opens the library; the function it returns lets its rows come. */
function open() {
  let come = () => {};
  const held = new Promise<void>((r) => (come = r));
  const { services } = makeServices({
    "GET /api/v1/library": async () => {
      await held;
      return libPage([libItem("t1")]);
    },
    "GET /api/v1/shared": () => ({ body: { items: [] } }),
  });
  renderWith(<LibraryPage />, services);
  return async () => {
    come();
    await act(() => vi.advanceTimersByTimeAsync(300));
    expect(screen.getByRole("link", { name: /^Artifact t1/ })).toBeTruthy();
  };
}

it.each([
  ["at once", 0],
  ["after the longest wait", 6000],
])("rows that come %s are followed by the artifact page's files, once", async (_, ms) => {
  const rows = open();
  await act(() => vi.advanceTimersByTimeAsync(ms));
  expect(fetchArtifactPage).not.toHaveBeenCalled();
  await rows();
  expect(fetchArtifactPage).toHaveBeenCalledTimes(1);
});

it("a library that itself came after the longest wait is followed by them too, as on a slow phone", async () => {
  afterFirstScreen(() => {});
  await vi.advanceTimersByTimeAsync(5000);
  await open()();
  expect(fetchArtifactPage).toHaveBeenCalledTimes(1);
});

it.each([
  ["at once", 0],
  ["after the longest wait", 5000],
])("a library opened from another screen that showed %s asks for nothing early", async (_, ms) => {
  afterFirstScreen(() => {});
  await vi.advanceTimersByTimeAsync(ms);
  firstScreenShows();
  await vi.advanceTimersByTimeAsync(300);
  await open()();
  expect(fetchArtifactPage).not.toHaveBeenCalled();
});
