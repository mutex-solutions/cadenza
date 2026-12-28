import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, within } from "@testing-library/react-native";
import { AppState } from "react-native";
import { heardFeatures } from "@cadenza/app-state";
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { storyValues } from "@cadenza/key-card/test/stories";
import { trustingTools } from "@cadenza/key-card/test/trusting";
import { fakeClient, InSource } from "../../test/source";
import { KeyHistory } from "./KeyHistory";

const { account = "", machine = "", id = "", request = "", pair = "", pair_sig = "" } = storyValues;

const rowOf = (over: Partial<KeyRequestRow>): KeyRequestRow => ({
  ...{ id, machine, warned: "no", request, sig: "", state: "closed", result: "exit", uses: 0, status: 0, mine: true },
  last_report_missing: false,
  ...over,
});

let front: (state: "active" | "background") => void;
const remove = jest.fn();
beforeEach(() => {
  remove.mockClear();
  jest.spyOn(AppState, "addEventListener").mockImplementation((_event, tell) => {
    front = tell as typeof front;
    return { remove } as unknown as ReturnType<typeof AppState.addEventListener>;
  });
});
afterEach(() => {
  jest.useRealTimers();
  jest.restoreAllMocks();
});

/** Until the rows on show are checked, one after another. */
const checked = () =>
  act(async () => {
    for (let turn = 0; turn < 500; turn++) await undefined;
  });

async function show(requests: KeyRequestRow[], fails = false) {
  const tools = trustingTools();
  const row = { account, machine };
  const compared = tools.crypto.checkPair(pair, pair_sig, row);
  if (!compared.ok) throw new Error(compared.why);
  const { public: pub, server, user } = compared.pair;
  await tools.pins.savePin(tools.store, row, { pub, server, user, name: "Studio", warn: "no" }, "compared");
  const answer = { requests, fails };
  const { client, call } = fakeClient({
    me: { owner_id: account },
    "key-requests": () => {
      if (answer.fails) throw new Error("away");
      return { requests: answer.requests };
    },
  });
  Object.assign(client, { baseUrl: "https://cadenza.example" });
  heardFeatures(client, ["agent-keys"]);
  const [onOpenRequest, onOpenComputer] = [jest.fn(), jest.fn()];
  await render(
    <InSource client={client} serverUrl="https://cadenza.example">
      <KeyHistory {...tools} onOpenRequest={onOpenRequest} onOpenComputer={onOpenComputer} />
    </InSource>,
  );
  await checked();
  const reads = () => call.mock.calls.filter(([name]) => name === "key-requests").length;
  return { answer, reads, onOpenRequest, onOpenComputer };
}

it("lists the one that waits first, and opens it, an old one, or its computer", async () => {
  const { onOpenRequest, onOpenComputer } = await show([
    rowOf({ id: "kr_old", result: "refused" }),
    rowOf({ state: "waiting", mine: false }),
  ]);
  const cells = screen.getAllByTestId(/^request-/);
  expect(cells.map((c) => c.props.testID as string)).toEqual([`request-${id}`, "request-kr_old"]);
  expect(cells[0]!.props.accessibilityLabel).toMatch(/^registry\.npmjs\.org, Studio · .+\nWaiting for you$/);
  // This one isn't the request that was signed, so it says only how it ended.
  expect(cells[1]!.props.accessibilityLabel).toBe("A request, Stopped before it was used");
  await fireEvent.press(cells[0]!);
  await fireEvent.press(cells[1]!);
  expect(onOpenRequest.mock.calls).toEqual([[id], ["kr_old"]]);
  await fireEvent.press(within(cells[0]!).getByLabelText("Go to Studio"));
  // For a screen reader, which can't reach a button inside another.
  await fireEvent(cells[1]!, "accessibilityAction", { nativeEvent: { actionName: "Go to the computer" } });
  expect(onOpenComputer.mock.calls).toEqual([[machine], [machine]]);
  expect(onOpenRequest).toHaveBeenCalledTimes(2);
});

it("offers another try when the list can't be read, and says when there are none", async () => {
  const { answer } = await show([], true);
  expect(screen.queryByText("No requests yet.")).toBeNull();
  answer.fails = false;
  await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
  await checked();
  expect(screen.getByText("No requests yet.")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
});

it("shows twenty, and more when asked", async () => {
  await show(Array.from({ length: 30 }, (_, n) => rowOf({ id: `kr_${n}` })));
  expect(screen.getAllByTestId(/^request-/)).toHaveLength(20);
  await fireEvent.press(screen.getByRole("button", { name: "Show more" }));
  expect(screen.getAllByTestId(/^request-/)).toHaveLength(30);
});

it("reads nothing while the app is away, and again when it comes back to the front", async () => {
  jest.useFakeTimers();
  const { answer, reads } = await show([]);
  answer.requests = [rowOf({ state: "waiting" })];
  await act(async () => front("background"));
  await act(async () => void (await jest.advanceTimersByTimeAsync(20_000)));
  expect(reads()).toBe(1);
  await act(async () => front("active"));
  await checked();
  expect([reads(), screen.getAllByTestId(/^request-/).length]).toEqual([2, 1]);
});

it("no longer listens once the screen is gone", async () => {
  await show([]);
  expect(remove).not.toHaveBeenCalled();
  await screen.unmount();
  expect(remove).toHaveBeenCalledTimes(1);
});
