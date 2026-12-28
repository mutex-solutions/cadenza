import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { Admin } from "@cadenza/app-transport/keysApi";
import { playSteps, screenSteps, storyValues, type StoryStep } from "@cadenza/key-card/test/stories";
import { trustingTools } from "@cadenza/key-card/test/trusting";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { KeyRequest } from "./KeyRequest.tsx";

const { account = "", machine = "", id = "", request = "", pair = "", pair_sig = "" } = storyValues;
const { deadline } = JSON.parse(request) as { deadline: number };

/** The request read once its program ended. */
const ended = screenSteps("a key, from pairing to the end").at(-1)!;
const read = (over: object): StoryStep => ({ ...ended, get: { ...ended.get, uses: 0, status: 0, result: "", ...over } });
const [stop] = screenSteps("stopped during use").slice(-1);

/** The page of one request, on a device that compared the computer's words, against a story of the server. */
async function show(steps: StoryStep[], { warn = "no" as Admin, paired = true } = {}) {
  const tools = trustingTools();
  const row = { account, machine };
  const checked = tools.crypto.checkPair(pair, pair_sig, row);
  if (!checked.ok) throw new Error(checked.why);
  const { public: pub, server, user } = checked.pair;
  if (paired) await tools.pins.savePin(tools.store, row, { pub, server, user, name: "Studio", warn }, "compared");
  const { client: played, left } = playSteps(steps);
  const network = { away: false };
  const call = vi.fn(async (name: string, options?: object) => {
    if (network.away) throw new ApiError("network", "Can't reach the server.", 0);
    return name === "me" ? { owner_id: account } : (played.call as (name: string, options?: object) => Promise<unknown>)(name, options);
  });
  const { services } = makeServices({});
  services.client = { ...services.client, baseUrl: played.baseUrl, call: call as unknown as Client["call"] };
  heardFeatures(services.client, ["agent-keys"]);
  const onOpenComputer = vi.fn();
  renderWith(<KeyRequest {...tools} id={id} onOpenComputer={onOpenComputer} />, services);
  await act(async () => undefined);
  const count = (name: string) => call.mock.calls.filter(([called]) => called === name).length;
  return { left, count, onOpenComputer, network, pin: () => tools.pins.readPin(tools.store, row) };
}

const lines = () => screen.getAllByRole("definition").map((dd) => `${dd.previousElementSibling?.textContent}: ${dd.textContent}`);
const buttons = () => screen.getAllByRole("button").map((b) => b.textContent);
const press = (name: string) => act(async () => void fireEvent.click(screen.getByRole("button", { name })));

beforeEach(() => void vi.useFakeTimers({ now: (deadline - 300) * 1000, toFake: ["Date", "setTimeout", "clearTimeout"] }));
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

it("shows how a key was used, and offers nothing but the way to its computer", async () => {
  const { onOpenComputer } = await show([ended]);
  expect(screen.getByRole("heading").textContent).toBe("Ended");
  expect(screen.getByText("registry.npmjs.org")).toBeTruthy();
  expect(lines().slice(0, 3)).toEqual(["Computer: Studio", "Key: npm token", "Use: Used 3 times, last reply 200"]);
  expect(screen.queryByRole("alert")).toBeNull();
  // None of the buttons of the list of computers, and no Stop for what is over.
  expect(buttons()).toEqual(["Go to this computer"]);
  await press("Go to this computer");
  expect(onOpenComputer).toHaveBeenCalledWith(machine);
});

it.each<[Admin, string]>([
  ["yes", "Sent to Studio, where agents run as an administrator. An agent there could take the key."],
  ["unknown", "Sent to Studio. Cadenza could not check it; an agent there may be able to take the key."],
])("shows the warning %s after the deadline, beside how it ended, and this browser keeps it", async (warned, text) => {
  vi.setSystemTime((deadline + 3600) * 1000);
  const { pin } = await show([read({ state: "closed", result: "exit", warned })]);
  expect(screen.getByRole("heading").textContent).toBe("Ended");
  expect(screen.getByRole("alert").textContent).toBe(text);
  expect((await pin())?.warn).toBe(warned);
});

it("of a key that was never opened it says what comes next, and not that an agent could take it", async () => {
  const { pin } = await show([read({ state: "closed", result: "admin", warned: "yes" })]);
  expect(screen.getByRole("heading").textContent).toBe("Not opened: Cadenza couldn't check this computer");
  expect(screen.getByText("The agent can ask again.")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
  // The card of the next request warns.
  expect((await pin())?.warn).toBe("yes");
});

it("shows a warning only this browser remembers", async () => {
  await show([ended], { warn: "yes" });
  expect(screen.getByRole("alert").textContent).toMatch(/^Sent to Studio, where agents run as an administrator/);
});

it("a browser that never compared the words sees how it stands, may stop it, and is told no name", async () => {
  await show([read({ state: "live", warned: "unknown", mine: false })], { paired: false });
  expect(screen.getByRole("heading").textContent).toBe("In use");
  expect(screen.getByRole("alert").textContent).toMatch(/^Sent to the computer\. Cadenza could not check it/);
  expect(screen.getByRole("region").textContent).not.toMatch(/npm|Studio/);
  expect(buttons()).toEqual(["Stop", "Go to this computer"]);
});

it("stops a key in use, and shows that it stops and then how it ended", async () => {
  const steps = [
    read({ state: "live" }),
    stop!,
    read({ state: "stopping" }),
    read({ state: "closed", result: "stop", uses: 1, status: 200 }),
  ];
  const { left, count } = await show(steps);
  fireEvent.click(screen.getByRole("button", { name: "Stop" }));
  expect(screen.getByRole("button", { name: "Stop" }).getAttribute("aria-busy")).toBe("true");
  await act(async () => undefined);
  expect(count("key-stop")).toBe(1);
  expect([screen.getByRole("heading").textContent, buttons()]).toEqual(["Stopping", ["Go to this computer"]]);
  await act(async () => void (await vi.advanceTimersByTimeAsync(5_000)));
  expect([screen.getByRole("heading").textContent, left()]).toEqual(["Stopped", []]);
  expect(lines()).toContain("Use: Used once, last reply 200");
});

it("says why Stop failed, and leaves the button", async () => {
  const { network } = await show([read({ state: "sent" }), read({ state: "sent" })]);
  network.away = true;
  await press("Stop");
  expect(screen.getByRole("alert").textContent).toContain("Can't reach the server.");
  expect(screen.getByRole<HTMLButtonElement>("button", { name: "Stop" }).disabled).toBe(false);
});

it("a use that was never reported says so", async () => {
  await show([read({ state: "closed", result: "off", last_report_missing: true })]);
  expect(lines()).toContain("Use: Last use not reported");
  expect(screen.queryByText(/Not used/)).toBeNull();
});
