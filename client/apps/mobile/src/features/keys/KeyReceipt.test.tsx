import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { heardFeatures } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { Admin } from "@cadenza/app-transport/keysApi";
import { playSteps, screenSteps, storyValues, type StoryStep } from "@cadenza/key-card/test/stories";
import { trustingTools } from "@cadenza/key-card/test/trusting";
import { fakeKeyPhone } from "../../test/keyPhone";
import { InSource } from "../../test/source";
import { KeyRequest } from "./KeyRequest";

const { account = "", machine = "", id = "", request = "", pair = "", pair_sig = "" } = storyValues;
const { deadline } = JSON.parse(request) as { deadline: number };

/** The request read once its program ended. */
const ended = screenSteps("a key, from pairing to the end").at(-1)!;
const read = (over: object): StoryStep => ({ ...ended, get: { ...ended.get, uses: 0, status: 0, result: "", ...over } });
const [stop] = screenSteps("stopped during use").slice(-1);

/** One request on a phone that compared the computer's words, against a story of the server. */
async function show(steps: StoryStep[], how: { paired?: boolean } = {}) {
  const tools = trustingTools();
  const row = { account, machine };
  const checked = tools.crypto.checkPair(pair, pair_sig, row);
  if (!checked.ok) throw new Error(checked.why);
  const { public: pub, server, user } = checked.pair;
  if (how.paired !== false) await tools.pins.savePin(tools.store, row, { pub, server, user, name: "Studio", warn: "no" }, "compared");
  const { client: played, left } = playSteps(steps);
  const network: { away: boolean; waits?: Promise<void> } = { away: false };
  const call = jest.fn(async (name: string, options?: object) => {
    await network.waits;
    if (network.away) throw new ApiError("network", "Can't reach the server.", 0);
    return name === "me" ? { owner_id: account } : (played.call as (name: string, options?: object) => Promise<unknown>)(name, options);
  });
  const client = { baseUrl: played.baseUrl, call } as unknown as Client;
  heardFeatures(client, ["agent-keys"]);
  const onOpenComputer = jest.fn();
  await render(
    <InSource client={client} serverUrl={played.baseUrl}>
      <KeyRequest {...tools} phone={fakeKeyPhone().phone} id={id} onOpenComputer={onOpenComputer} />
    </InSource>,
  );
  await act(async () => undefined);
  const count = (name: string) => call.mock.calls.filter(([called]) => called === name).length;
  return { left, count, onOpenComputer, network, pin: () => tools.pins.readPin(tools.store, row) };
}

const title = () => screen.getByRole("header").props.children as string;
const has = (name: string) => screen.queryByRole("button", { name }) !== null;
const press = async (name: string) => {
  await fireEvent.press(screen.getByRole("button", { name }));
  await act(async () => undefined);
};

beforeEach(() => void jest.spyOn(Date, "now").mockReturnValue((deadline - 300) * 1000));
afterEach(() => void jest.restoreAllMocks());

it("shows how a key was used, and offers nothing but the way to its computer", async () => {
  const { onOpenComputer } = await show([ended]);
  expect(title()).toBe("Ended");
  for (const text of ["registry.npmjs.org", "Studio", "npm token", "Used 3 times, last reply 200"])
    expect(screen.getByText(text)).toBeTruthy();
  expect(screen.queryByText(/administrator|could not check/)).toBeNull();
  // None of the buttons of the list of computers, and no Stop for what is over.
  expect(screen.getAllByRole("button")).toHaveLength(1);
  await press("Go to this computer");
  expect(onOpenComputer).toHaveBeenCalledWith(machine);
});

it.each<[Admin, string]>([
  ["yes", "Sent to Studio, where agents run as an administrator. An agent there could take the key."],
  ["unknown", "Sent to Studio. Cadenza could not check it; an agent there may be able to take the key."],
])("shows the warning %s after the deadline, beside how it ended, and the phone keeps it", async (warned, text) => {
  jest.spyOn(Date, "now").mockReturnValue((deadline + 3600) * 1000);
  const { pin } = await show([read({ state: "closed", result: "exit", warned })]);
  expect([title(), !!screen.getByText(text)]).toEqual(["Ended", true]);
  expect((await pin())?.warn).toBe(warned);
});

it("of a key that was never opened it says what comes next, and not that an agent could take it", async () => {
  await show([read({ state: "closed", result: "admin", warned: "yes" })]);
  expect(title()).toBe("Not opened: Cadenza couldn't check this computer");
  expect(screen.getByText("The agent can ask again.")).toBeTruthy();
  expect(screen.queryByText(/administrator|could take/)).toBeNull();
});

it("a phone that never compared the words sees how it stands, may stop it, and is told no name", async () => {
  await show([read({ state: "live", warned: "unknown", mine: false })], { paired: false });
  expect(title()).toBe("In use");
  expect(screen.getByText(/^Sent to the computer\. Cadenza could not check it/)).toBeTruthy();
  expect(JSON.stringify(screen.toJSON())).not.toMatch(/npm|Studio/);
  expect(has("Stop")).toBe(true);
});

it("stops a key in use once, and shows that it stops", async () => {
  const { left, count, network } = await show([read({ state: "live" }), stop!, read({ state: "stopping" })]);
  let answers!: () => void;
  network.waits = new Promise<void>((done) => (answers = done));
  await press("Stop");
  expect(screen.getByRole("button", { name: "Stop" }).props.accessibilityState).toEqual({ disabled: true, busy: true });
  answers();
  await act(async () => undefined);
  expect([title(), has("Stop"), count("key-stop"), left()]).toEqual(["Stopping", false, 1, []]);
});

it("says why Stop failed, and leaves the button", async () => {
  const { network } = await show([read({ state: "sent" })]);
  network.away = true;
  await press("Stop");
  expect(screen.getByText("Can't reach the server.")).toBeTruthy();
  expect(has("Stop")).toBe(true);
});
