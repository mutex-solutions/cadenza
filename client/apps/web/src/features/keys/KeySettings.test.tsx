import { act, fireEvent, screen } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { KeySettings } from "./KeySettings.tsx";
import type { ComputerSlot, HistorySlot, RequestSlot } from "./slots.ts";

const { shown, stand } = vi.hoisted(() => {
  const shown = { slot: "", props: {} as unknown };
  const stand = (slot: string) => (props: unknown) => {
    Object.assign(shown, { slot, props });
    return slot;
  };
  return { shown, stand };
});
vi.mock("./KeyComputers.tsx", () => ({ KeyComputers: stand("computers") }));
vi.mock("./KeyHistory.tsx", () => ({ KeyHistory: stand("history") }));
vi.mock("./KeyCard.tsx", () => ({ KeyCard: stand("card") }));
vi.mock("./KeyReceipt.tsx", () => ({ KeyReceipt: stand("receipt") }));
beforeEach(() => Object.assign(shown, { slot: "", props: {} }));

async function open(part?: string) {
  const row = { id: "kr_1", state: "waiting" } as KeyRequestRow;
  const { services } = makeServices({ "GET /api/v1/key-requests/kr_1": () => ({ body: row }) });
  services.client = { ...services.client, baseUrl: "https://cadenza.example.com" };
  heardFeatures(services.client, ["agent-keys"]);
  renderWith(<KeySettings part={part} />, services);
  await act(async () => undefined);
  return row;
}

it("shows a request's card while it waits, its receipt after, and leads on to its computer", async () => {
  const row = await open("kr_1");
  await vi.waitFor(() => expect(shown.slot).toBe("card"));
  row.state = "sent";
  await act(async () => (shown.props as RequestSlot).reload());
  await vi.waitFor(() => expect(shown.slot).toBe("receipt"));
  await act(async () => (shown.props as RequestSlot).onOpenComputer("m_1"));
  expect([shown.slot, (shown.props as ComputerSlot).machine]).toEqual(["computers", "m_1"]);
});

it("closes a missing request's card even when the server still offers keys", async () => {
  let missing = false;
  const { services } = makeServices({
    // With the server's own words: a bare 404 is a proxy's, whose server is away.
    "GET /api/v1/key-requests/kr_1": () =>
      missing
        ? { status: 404, body: { error: { kind: "not_found", message: "no such request" } } }
        : { body: { id: "kr_1", state: "waiting" } },
    "GET /api/v1/version": () => ({ body: { features: ["agent-keys"] } }),
  });
  services.client = { ...services.client, baseUrl: "https://cadenza.example.com" };
  heardFeatures(services.client, ["agent-keys"]);
  renderWith(<KeySettings part="kr_1" />, services);
  expect(await screen.findByText("card")).toBeTruthy();
  missing = true;
  await act(async () => (shown.props as RequestSlot).reload());
  await vi.waitFor(() => expect(screen.queryByText("card")).toBeNull());
});

it("offers another try when a request can't be read at first, and keeps a card when that happens later", async () => {
  let status = 500;
  const { services } = makeServices({
    "GET /api/v1/key-requests/kr_1": () =>
      status === 200
        ? { body: { id: "kr_1", state: "sent" } }
        : { status, body: { error: { kind: "internal", message: "Something went wrong." } } },
  });
  services.client = { ...services.client, baseUrl: "https://cadenza.example.com" };
  heardFeatures(services.client, ["agent-keys"]);
  renderWith(<KeySettings part="kr_1" />, services);
  const again = await screen.findByRole("button", { name: "Try again" });
  expect(shown.slot).toBe("");
  status = 200;
  fireEvent.click(again);
  expect(await screen.findByText("receipt")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  status = 500;
  await act(async () => (shown.props as RequestSlot).reload());
  await act(async () => undefined);
  expect([!!screen.queryByText("receipt"), screen.queryByRole("button", { name: "Try again" })]).toEqual([true, null]);
});

it("opens at the computer in the address, and a request from the history", async () => {
  await open("m_2");
  expect([shown.slot, (shown.props as ComputerSlot).machine]).toEqual(["computers", "m_2"]);
  fireEvent.click(screen.getByRole("radio", { name: "History" }));
  expect(shown.slot).toBe("history");
  await act(async () => (shown.props as HistorySlot).onOpenRequest("kr_1"));
  await vi.waitFor(() => expect(shown.slot).toBe("card"));
  fireEvent.click(screen.getByRole("button", { name: "All requests" }));
  expect([shown.slot, screen.queryByRole("button", { name: "All requests" })]).toEqual(["history", null]);
  fireEvent.click(screen.getByRole("radio", { name: "Computers" }));
  expect([shown.slot, (shown.props as ComputerSlot).machine]).toEqual(["computers", undefined]);
});
