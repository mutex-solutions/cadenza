import { expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { heardFeatures } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { KeySettings } from "./KeySettings";
import type { ComputerSlot, HistorySlot, RequestSlot } from "./slots";

const mockShown = { slot: "", props: {} as unknown };
// Hoisted, for the mocks below are made before anything else here runs.
function mockStand(slot: string) {
  return (props: unknown) => {
    Object.assign(mockShown, { slot, props });
    return jest.requireActual<typeof import("react")>("react").createElement("Slot", { testID: slot });
  };
}
jest.mock("./KeyComputers", () => ({ KeyComputers: mockStand("computers") }));
jest.mock("./KeyHistory", () => ({ KeyHistory: mockStand("history") }));
jest.mock("./KeyCard", () => ({ KeyCard: mockStand("card") }));
jest.mock("./KeyReceipt", () => ({ KeyReceipt: mockStand("receipt") }));

async function open(at: { machine?: string; request?: string }, state = "waiting") {
  const { client, call } = fakeClient({
    "key-request": () => {
      if (state === "missing") throw new ApiError("not_found", "no such request", 404);
      if (state === "away") throw new ApiError("network", "Can't reach the server.", 0);
      return { id: "kr_1", state };
    },
    version: { features: ["agent-keys"] },
  });
  Object.assign(client, { baseUrl: "https://cadenza.example.com" });
  heardFeatures(client, ["agent-keys"]);
  const { Wrapper } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client} serverUrl="https://cadenza.example.com">
        <KeySettings {...at} onBack={() => undefined} />
      </InSource>
    </Wrapper>,
  );
  await act(async () => undefined);
  return { call, becomes: (next: string) => (state = next) };
}

it("shows a request's card while it waits, its receipt after, and leads on to its computer", async () => {
  const { call, becomes } = await open({ request: "kr_1" });
  expect(call).toHaveBeenCalledWith("key-request", expect.objectContaining({ params: { id: "kr_1" } }));
  expect(mockShown.slot).toBe("card");
  becomes("sent");
  await act(async () => (mockShown.props as RequestSlot).reload());
  expect(mockShown.slot).toBe("receipt");
  await act(async () => (mockShown.props as RequestSlot).onOpenComputer("m_1"));
  expect([mockShown.slot, (mockShown.props as ComputerSlot).machine]).toEqual(["computers", "m_1"]);
});

it("offers another try when a request can't be read at first, and keeps a receipt when that happens later", async () => {
  const { becomes } = await open({ request: "kr_1" }, "away");
  expect(screen.getByText("Can't reach the server.")).toBeTruthy();
  becomes("sent");
  await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
  expect(screen.getByTestId("receipt")).toBeTruthy();
  becomes("away");
  await act(async () => (mockShown.props as RequestSlot).reload());
  expect(screen.getByTestId("receipt")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
});

it("opens at a computer, and a request from the history", async () => {
  await open({ machine: "m_2" });
  expect([mockShown.slot, (mockShown.props as ComputerSlot).machine]).toEqual(["computers", "m_2"]);
  await fireEvent.press(screen.getByRole("tab", { name: "History" }));
  expect(mockShown.slot).toBe("history");
  await act(async () => (mockShown.props as HistorySlot).onOpenRequest("kr_1"));
  expect(mockShown.slot).toBe("card");
  await fireEvent.press(screen.getByRole("button", { name: "All requests" }));
  expect([mockShown.slot, screen.queryByRole("button", { name: "All requests" })]).toEqual(["history", null]);
});

it("says before any words are compared that this app can't take a key", async () => {
  await open({});
  expect(screen.getByText("This app can't take a key. Answer in a browser, but not on the computer that asks.")).toBeTruthy();
  await fireEvent.press(screen.getByRole("tab", { name: "History" }));
  expect(screen.queryByText(/Answer in a browser/)).toBeNull();
});

it("closes a missing request's card even when the server still offers keys", async () => {
  const { becomes } = await open({ request: "kr_1" });
  expect(screen.getByTestId("card")).toBeTruthy();
  becomes("missing");
  await act(async () => (mockShown.props as RequestSlot).reload());
  expect(screen.queryByTestId("card")).toBeNull();
});
