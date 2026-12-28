import { expect, it } from "@jest/globals";
import { act, fireEvent, render, screen, within } from "@testing-library/react-native";
import { heardFeatures } from "@cadenza/app-state";
import { storyValues } from "@cadenza/key-card/test/stories";
import { trustingTools } from "@cadenza/key-card/test/trusting";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { KeyComputers } from "./KeyComputers";

const value = (name: string) => storyValues[name] ?? "";
const machine = value("machine");

async function open(over: object = {}, tools = trustingTools(), at?: string, first: string | RegExp = /Studio|Desk/) {
  const row = { machine, name: "Studio", state: "pending", round: 4, warned: "no", statement: value("pair"), sig: "", ...over };
  const { client, call } = fakeClient({
    me: { owner_id: value("account") },
    "key-helpers": () => ({ helpers: [{ ...row }] }),
    "key-helper-approve": () => ({ state: (row.state = "approved"), warned: row.warned }),
    "key-helper-block": () => ({ state: (row.state = "blocked") }),
    "key-helper-remove": () => ({ state: (row.state = "removed") }),
  });
  Object.assign(client, { baseUrl: "https://cadenza.example" });
  heardFeatures(client, ["agent-keys"]);
  const { Wrapper } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client} serverUrl="https://cadenza.example">
        <KeyComputers {...tools} machine={at} />
      </InSource>
    </Wrapper>,
  );
  await screen.findAllByText(first);
  await act(async () => undefined);
  const sent = () =>
    call.mock.calls
      .filter(([name]) => /^key-helper-/.test(name))
      .map(([name, options]) => [name, (options as { body?: object } | undefined)?.body]);
  return { sent };
}

const press = async (name: string) => {
  await fireEvent.press(screen.getByRole("button", { name }));
  await act(async () => undefined);
};
const has = (name: string) => screen.queryByRole("button", { name }) !== null;

it("allows a computer after its eight words, under the name typed", async () => {
  const { sent } = await open();
  await fireEvent.press(screen.getByTestId(`computer-${machine}`));
  await press("Compare words");
  const sheet = within(screen.getByTestId("pair-helper"));
  expect(sheet.getAllByText(/^[1-8] +[a-z]+$/)).toHaveLength(8);
  expect(sheet.getByText("cadenza-keyhelper words")).toBeTruthy();
  expect(sheet.getByText("This helper serves the user dana at https://cadenza.example.")).toBeTruthy();
  expect(sheet.getByText(/^On Studio, run this in a login where no agent runs/)).toBeTruthy();
  expect(sheet.getByText(/Don't use su, sudo or ssh in the agent's account/)).toBeTruthy();
  expect(sheet.getByText(/If one is different, don't allow this computer/)).toBeTruthy();
  expect(sheet.getByText(/the computer has no other login/)).toBeTruthy();
  expect(sent()).toEqual([]);
  await fireEvent.changeText(screen.getByLabelText("Computer"), "Desk");
  await fireEvent.press(screen.getByRole("checkbox"));
  await press("Allow requests from Desk");
  expect(sent()).toEqual([["key-helper-approve", { helper: value("helper"), round: 4, warn: "unknown" }]]);
  expect(screen.queryByTestId("pair-helper")).toBeNull();
  expect(screen.getByText(/Allowed Cadenza could not check Desk\./)).toBeTruthy();
  expect([has("Block requests from Desk"), has("Remove Desk"), has("Compare words")]).toEqual([true, true, false]);
});

it("blocks at once, allows again on a press, and asks before it removes", async () => {
  const { sent } = await open();
  await fireEvent.press(screen.getByTestId(`computer-${machine}`));
  await press("Compare words");
  await press("Allow requests from Studio");
  await press("Block requests from Studio");
  expect(has("Block requests from Studio")).toBe(false);
  await press("Allow requests from Studio again");
  await press("Remove Studio");
  expect(sent()).toHaveLength(3);
  expect(screen.getByText(/Its open requests end/)).toBeTruthy();
  await fireEvent.press(screen.getByTestId("confirm-action"));
  await act(async () => undefined);
  expect(sent().map(([name]) => name)).toEqual(["key-helper-approve", "key-helper-block", "key-helper-approve", "key-helper-remove"]);
  expect(sent()[2]?.[1]).toMatchObject({ unblock: true });
  expect(screen.getByText("No computer has a key helper yet. Install it on one, then run cadenza key pair there.")).toBeTruthy();
});

it("says that agents can take a key, and that a helper could not be checked", async () => {
  const { sent } = await open({ warned: "yes", state: "approved" }, trustingTools("signature"), machine);
  expect(screen.getByText(/An agent on Studio can take this key\./)).toBeTruthy();
  expect(screen.getByText(/Agents there run as an administrator/)).toBeTruthy();
  expect(screen.getByText(/could not check this computer's helper/)).toBeTruthy();
  expect([has("Remove Studio"), has("Block requests from Studio"), has("Compare words")]).toEqual([true, false, false]);
  expect(sent()).toEqual([]);
});

it("says that a computer has a new helper, and shows its warning again beside the words", async () => {
  const tools = trustingTools();
  const old = { pub: new Uint8Array(32), server: "https://cadenza.example", name: "Desk", user: "dana", warn: "no" as const };
  await tools.pins.savePin(tools.store, { account: value("account"), machine }, old, "compared");
  const { sent } = await open({ warned: "yes" }, tools, machine);
  expect(await screen.findByText(/^Desk has a new helper\. Compare its words/)).toBeTruthy();
  await press("Compare words");
  expect(within(screen.getByTestId("pair-helper")).getByText("An agent on Desk can take this key.")).toBeTruthy();
  expect(sent()).toEqual([]);
});

it("asks for an update when the helper is newer than this app", async () => {
  await open({}, trustingTools("update"), machine);
  expect(await screen.findByText("Update Cadenza to use this computer.")).toBeTruthy();
});

it("names the button as the computer will be called", async () => {
  const { sent } = await open({}, trustingTools(), machine);
  await press("Compare words");
  await fireEvent.changeText(screen.getByLabelText("Computer"), "x".repeat(70));
  await press(`Allow requests from ${"x".repeat(60)}`);
  expect(sent()).toHaveLength(1);
});

it("keeps the words open when no name is typed", async () => {
  const { sent } = await open({}, trustingTools(), machine);
  await press("Compare words");
  await fireEvent.changeText(screen.getByLabelText("Computer"), " ");
  await press("Allow requests from Studio");
  expect(within(screen.getByTestId("pair-helper")).getByText("Type a name first.")).toBeTruthy();
  expect(sent()).toEqual([]);
});

it("shows the words before a blocked computer is allowed again where they were never compared", async () => {
  const { sent } = await open({ state: "blocked" }, trustingTools(), machine);
  await press("Allow requests from Studio again");
  expect(within(screen.getByTestId("pair-helper")).getByText("cadenza-keyhelper words")).toBeTruthy();
  expect(sent()).toEqual([]);
  expect(within(screen.getByTestId("pair-helper")).getByRole("button", { name: "Allow requests from Studio again" })).toBeTruthy();
});

it("offers to read the list again when it could not be read", async () => {
  const tools = trustingTools();
  const { get } = tools.store;
  tools.store.get = () => ((tools.store.get = get), Promise.reject(new Error("locked")));
  await open({}, tools, undefined, "Try again");
  await press("Try again");
  expect(screen.getByTestId(`computer-${machine}`)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
});
