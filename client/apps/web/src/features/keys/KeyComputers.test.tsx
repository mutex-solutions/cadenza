import { act, fireEvent, screen, within } from "@testing-library/react";
import { expect, it } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import type { KeyHelperRow } from "@cadenza/app-transport/keysApi";
import { storyValues } from "@cadenza/key-card/test/stories";
import { trustingTools } from "@cadenza/key-card/test/trusting";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { KeyComputers } from "./KeyComputers.tsx";

const value = (name: string) => storyValues[name] ?? "";
const machine = value("machine");

async function open(over: Partial<KeyHelperRow> = {}, tools = trustingTools(), at?: string, first = /Studio|Desk/) {
  const row = { machine, name: "Studio", state: "pending", round: 4, warned: "no", statement: value("pair"), sig: "", ...over };
  const { services, f } = makeServices({
    "GET /api/v1/me": () => ({ body: { owner_id: value("account"), role: "owner" } }),
    "GET /api/v1/key-helpers": () => ({ body: { helpers: [row] } }),
    [`POST /api/v1/key-helpers/${machine}/approve`]: () => ({ body: { state: (row.state = "approved"), warned: row.warned } }),
    [`POST /api/v1/key-helpers/${machine}/block`]: () => ({ body: { state: (row.state = "blocked") } }),
    [`DELETE /api/v1/key-helpers/${machine}`]: () => ({ body: { state: (row.state = "removed") } }),
  });
  services.client = { ...services.client, baseUrl: "https://cadenza.example" };
  heardFeatures(services.client, ["agent-keys"]);
  const view = renderWith(<KeyComputers {...tools} machine={at} />, services);
  await screen.findByRole("button", { name: first });
  const sent = () => f.calls.filter((c) => c.method !== "GET").map((c) => [c.method, c.url.split("/").pop(), c.body]);
  return { sent, tools, view };
}

const press = (name: string | RegExp) => act(async () => void fireEvent.click(screen.getByRole("button", { name })));
const buttons = () =>
  within(screen.getByRole("list"))
    .getAllByRole("button")
    .slice(1)
    .map((b) => b.textContent);

it("allows a computer after its eight words, under the name typed, and shows the way to read them", async () => {
  const { sent } = await open();
  await press(/Studio/);
  expect(buttons()).toEqual(["Compare words", "Remove Studio"]);
  await press("Compare words");
  const dialog = within(screen.getByRole("dialog"));
  expect(dialog.getAllByRole("listitem").map((li) => li.textContent)).toHaveLength(8);
  expect(dialog.getByText("cadenza-keyhelper words")).toBeTruthy();
  expect(dialog.getByText("This helper serves the user dana at https://cadenza.example.")).toBeTruthy();
  expect(dialog.getByText(/^On Studio, run this in a login where no agent runs/)).toBeTruthy();
  expect(dialog.getByText(/Don't use su, sudo or ssh in the agent's account/)).toBeTruthy();
  expect(dialog.getByText(/If one is different, don't allow this computer/)).toBeTruthy();
  expect(dialog.getByText(/the computer has no other login/)).toBeTruthy();
  expect(sent()).toEqual([]);
  fireEvent.change(dialog.getByLabelText("Computer"), { target: { value: "Desk" } });
  fireEvent.click(dialog.getByRole("checkbox"));
  await press("Allow requests from Desk");
  expect(sent()).toEqual([["POST", "approve", { helper: value("helper"), round: 4, warn: "unknown" }]]);
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByText("Allowed")).toBeTruthy();
  expect(screen.getByText("Cadenza could not check Desk.")).toBeTruthy();
  expect(buttons()).toEqual(["Block requests from Desk", "Remove Desk"]);
});

it("blocks at once, allows again on a press, and asks before it removes", async () => {
  const { sent } = await open();
  await press(/Studio/);
  await press("Compare words");
  await press("Allow requests from Studio");
  await press("Block requests from Studio");
  expect(buttons()).toEqual(["Allow requests from Studio again", "Remove Studio"]);
  await press("Allow requests from Studio again");
  const before = sent().length;
  await press("Remove Studio");
  expect(sent().length).toBe(before);
  const sure = within(screen.getByRole("dialog"));
  expect(sure.getByText(/Its open requests end/)).toBeTruthy();
  await act(async () => void fireEvent.click(sure.getByRole("button", { name: "Remove Studio" })));
  expect(sent().map(([, what]) => what)).toEqual(["approve", "block", "approve", machine]);
  expect(sent()[2]?.[2]).toMatchObject({ unblock: true });
  expect(screen.getByText("No computer has a key helper yet. Install it on one, then run cadenza key pair there.")).toBeTruthy();
});

it("says that agents can take a key, and that a helper could not be checked", async () => {
  const { sent } = await open({ warned: "yes", state: "approved" }, trustingTools("signature"), machine);
  expect(screen.getByText("An agent on Studio can take this key.")).toBeTruthy();
  expect(screen.getByText(/Agents there run as an administrator/)).toBeTruthy();
  expect(await screen.findByText(/could not check this computer's helper/)).toBeTruthy();
  expect(buttons()).toEqual(["Remove Studio"]);
  expect(sent()).toEqual([]);
});

it("says that a computer has a new helper, and shows its warning again beside the words", async () => {
  const tools = trustingTools();
  const old = { pub: new Uint8Array(32), server: "https://cadenza.example", name: "Desk", user: "dana", warn: "no" as const };
  await tools.pins.savePin(tools.store, { account: value("account"), machine }, old, "compared");
  const { sent } = await open({ warned: "yes" }, tools, machine);
  expect(await screen.findByText(/^Desk has a new helper\. Compare its words/)).toBeTruthy();
  await press("Compare words");
  expect(within(screen.getByRole("dialog")).getByText("An agent on Desk can take this key.")).toBeTruthy();
  expect(sent()).toEqual([]);
});

it("asks for an update when the helper is newer than this app", async () => {
  await open({}, trustingTools("update"), machine);
  expect(await screen.findByText("Update Cadenza to use this computer.")).toBeTruthy();
});

it("names the button as the computer will be called", async () => {
  const { sent } = await open({}, trustingTools(), machine);
  await press("Compare words");
  fireEvent.change(screen.getByLabelText("Computer"), { target: { value: "x".repeat(70) } });
  await press(`Allow requests from ${"x".repeat(60)}`);
  expect(sent()).toHaveLength(1);
});

it("keeps the words open when no name is typed", async () => {
  const { sent } = await open({}, trustingTools(), machine);
  await press("Compare words");
  fireEvent.change(screen.getByLabelText("Computer"), { target: { value: " " } });
  await press("Allow requests from Studio");
  expect(within(screen.getByRole("dialog")).getByText("Type a name first.")).toBeTruthy();
  expect(sent()).toEqual([]);
});

it("shows the words before a blocked computer is allowed again where they were never compared", async () => {
  const { sent } = await open({ state: "blocked" }, trustingTools(), machine);
  await press("Allow requests from Studio again");
  expect(within(screen.getByRole("dialog")).getByText("cadenza-keyhelper words")).toBeTruthy();
  expect(sent()).toEqual([]);
  expect(within(screen.getByRole("dialog")).getByRole("button", { name: "Allow requests from Studio again" })).toBeTruthy();
});

it("offers to read the list again when it could not be read", async () => {
  const tools = trustingTools();
  const { get } = tools.store;
  tools.store.get = () => ((tools.store.get = get), Promise.reject(new Error("locked")));
  await open({}, tools, undefined, /Try again/);
  await press("Try again");
  expect(screen.getByRole("button", { name: /Studio/ })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
});
