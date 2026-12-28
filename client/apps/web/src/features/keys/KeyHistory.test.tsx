import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { storyValues } from "@cadenza/key-card/test/stories";
import { trustingTools } from "@cadenza/key-card/test/trusting";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { KeyHistory } from "./KeyHistory.tsx";

const { account = "", machine = "", id = "", request = "", pair = "", pair_sig = "" } = storyValues;

const rowOf = (over: Partial<KeyRequestRow>): KeyRequestRow => ({
  ...{ id, machine, warned: "no", request, sig: "", state: "closed", result: "exit", uses: 0, status: 0, mine: true },
  last_report_missing: false,
  ...over,
});

async function show(requests: KeyRequestRow[]) {
  const tools = trustingTools();
  const row = { account, machine };
  const checked = tools.crypto.checkPair(pair, pair_sig, row);
  if (!checked.ok) throw new Error(checked.why);
  const { public: pub, server, user } = checked.pair;
  await tools.pins.savePin(tools.store, row, { pub, server, user, name: "Studio", warn: "no" }, "compared");
  const answer = { requests, status: 200 };
  const { services, f } = makeServices({
    "GET /api/v1/me": () => ({ body: { owner_id: account, role: "owner" } }),
    "GET /api/v1/key-requests": () =>
      answer.status === 200
        ? { body: { requests: answer.requests } }
        : { status: answer.status, body: { error: { kind: "internal", message: "Something went wrong." } } },
  });
  services.client = { ...services.client, baseUrl: "https://cadenza.example" };
  heardFeatures(services.client, ["agent-keys"]);
  const [onOpenRequest, onOpenComputer] = [vi.fn(), vi.fn()];
  const open = () => renderWith(<KeyHistory {...tools} onOpenRequest={onOpenRequest} onOpenComputer={onOpenComputer} />, services);
  const reads = () => f.calls.filter((c) => c.url.endsWith("/key-requests")).length;
  return { open, answer, reads, onOpenRequest, onOpenComputer };
}

const texts = () => screen.getAllByRole("listitem").map((li) => li.textContent);

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it("lists the one that waits first, and opens it, an old one, or its computer", async () => {
  const { open, onOpenRequest, onOpenComputer } = await show([
    rowOf({ id: "kr_old", result: "refused" }),
    rowOf({ state: "waiting", mine: false }),
  ]);
  open();
  await screen.findByText("registry.npmjs.org");
  expect(texts()[0]).toMatch(/^registry\.npmjs\.orgStudio · .+Waiting for you$/);
  // This one isn't the request that was signed, so it says only how it ended.
  expect(texts()[1]).toBe("A requestStopped before it was used");
  // None of the buttons of the list of computers.
  expect(screen.getAllByRole("button")).toHaveLength(4);
  fireEvent.click(screen.getByRole("button", { name: /Waiting for you/ }));
  fireEvent.click(screen.getByRole("button", { name: /Stopped before/ }));
  expect(onOpenRequest.mock.calls).toEqual([[id], ["kr_old"]]);
  fireEvent.click(screen.getByRole("button", { name: "Go to Studio" }));
  expect(onOpenComputer).toHaveBeenCalledWith(machine);
});

it("says when there are none, and offers another try when they can't be read", async () => {
  const { open, answer } = await show([]);
  answer.status = 500;
  open();
  const again = await screen.findByRole("button", { name: "Try again" });
  expect(screen.queryByText("No requests yet.")).toBeNull();
  answer.status = 200;
  fireEvent.click(again);
  expect(await screen.findByText("No requests yet.")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

it("shows twenty, and more when asked", async () => {
  const { open } = await show(Array.from({ length: 30 }, (_, n) => rowOf({ id: `kr_${n}` })));
  open();
  const more = await screen.findByRole("button", { name: "Show more" });
  expect(texts()).toHaveLength(20);
  fireEvent.click(more);
  expect(texts()).toHaveLength(30);
  expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
});

it("reads nothing while the page is hidden, and again when the person comes back to it", async () => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"], shouldAdvanceTime: true });
  const { open, answer, reads } = await show([]);
  open();
  await screen.findByText("No requests yet.");
  const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
  await act(async () => void (await vi.advanceTimersByTimeAsync(20_000)));
  expect(reads()).toBe(1);
  answer.requests = [rowOf({ state: "waiting" })];
  hidden.mockReturnValue(false);
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
  expect(await screen.findByText("Waiting for you")).toBeTruthy();
  expect(reads()).toBe(2);
});

it("reads nothing when it opens in a hidden page", async () => {
  const { open, reads } = await show([]);
  const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  open();
  await act(async () => undefined);
  expect(reads()).toBe(0);
  hidden.mockReturnValue(false);
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
  expect(await screen.findByText("No requests yet.")).toBeTruthy();
});

it("no longer listens once the screen is gone", async () => {
  const { open } = await show([]);
  const [heard, dropped] = [vi.spyOn(document, "addEventListener"), vi.spyOn(document, "removeEventListener")];
  const { unmount } = open();
  await screen.findByText("No requests yet.");
  const mine = heard.mock.calls.find(([name]) => name === "visibilitychange");
  expect(mine).toBeDefined();
  unmount();
  expect(dropped.mock.calls).toContainEqual(mine);
});
