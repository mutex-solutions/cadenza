import { act, screen } from "@testing-library/react-native";
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { LOST_MS, SLIDE_MS } from "../../lib/modalTurns";
import { ANIMATION, freshIos, ios } from "../../test/iosModal";
import { openShare } from "../../test/share";

jest.unmock("../../lib/modalTurns");
jest.mock("react-native/Libraries/Modal/Modal", () => jest.requireActual("../../test/iosModal"));
jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));

beforeEach(() => {
  jest.useFakeTimers();
  freshIos();
});
afterEach(async () => {
  await later(SLIDE_MS + LOST_MS);
  jest.useRealTimers();
});

/** In steps, as React draws only at the end of each. */
async function later(ms: number) {
  for (let t = 0; t < ms; t += 100) await act(async () => void (await jest.advanceTimersByTimeAsync(100)));
}

it.each([100, 300, 700])(
  "shows Share when the server answers after %i ms, while the sheet that waits for it may still slide up",
  async (ms) => {
    const answer = async () => {
      await new Promise((done) => setTimeout(done, ms));
      return { copies: [] };
    };
    const { onClose } = await openShare({ over: { "artifact-copies": answer }, opened: () => later(ms + 3 * ANIMATION + 100) });
    expect(ios.stuck).toBe(0);
    expect(ios.dropped).toBe(0);
    expect(screen.getByRole("tab", { name: "Publish" })).toBeTruthy();
    expect(screen.queryByText("Loading…")).toBeNull();
    expect(onClose).not.toHaveBeenCalled();
  },
);
