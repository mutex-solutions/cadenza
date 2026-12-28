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
const KEY = "npm_made_up_for_this_test";

const whole = screenSteps("a key, from pairing to the end").slice(3);
/** Up to the field: the request, the repeated approval, the request again. */
const opening = whole.slice(0, 4);
const grows = screenSteps("a warning that grows before the key is sent");

/** The page of one request, on a device that compared the computer's words, against a story of the server. */
async function show(steps: StoryStep[], { warn = "no" as Admin, paired = true, refuse = undefined as "signature" | undefined } = {}) {
  const tools = trustingTools(refuse);
  const row = { account, machine };
  const checked = trustingTools().crypto.checkPair(pair, pair_sig, row);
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
  const view = renderWith(<KeyRequest {...tools} id={id} onOpenComputer={onOpenComputer} />, services);
  await act(async () => undefined);
  const count = (name: string) => call.mock.calls.filter(([called]) => called === name).length;
  return { left, count, onOpenComputer, view, services, network };
}

const field = () => screen.queryByLabelText<HTMLInputElement>("npm key");
const type = (value: string) => fireEvent.change(field()!, { target: { value } });
const press = (name: string) => act(async () => void fireEvent.click(screen.getByRole("button", { name })));

beforeEach(() => void vi.spyOn(Date, "now").mockReturnValue((deadline - 300) * 1000));
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

it("says what every request means, takes the key and sends it once", async () => {
  const { left, count } = await show(whole);
  const until = new Date(deadline * 1000).toTimeString().slice(0, 5);
  const use = `Programs and agents on Studio can use this key at registry.npmjs.org until ${until} and see the replies. A reply could contain the key. Use a read-only key.`;
  expect(screen.getByText(use)).toBeTruthy();
  const web = screen.getByText("A changed page can read what you type here. The phone app is safer.");
  expect(web.compareDocumentPosition(field()!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
  expect([field()!.type, field()!.autocomplete]).toEqual(["password", "off"]);
  type(KEY);
  await press("Send");
  expect(left()).toEqual([]);
  expect(count("key-answer")).toBe(1);
  // It waits no more, so its receipt stands there.
  expect(screen.queryByRole("article")).toBeNull();
});

it.each<[Admin, string]>([
  [
    "yes",
    "An agent on Studio can take this key. Agents there run as an administrator, so the helper cannot keep the key from them. Send only a key you would give the agent itself.",
  ],
  [
    "unknown",
    "Cadenza could not check Studio. An agent there may be able to take this key. Send only a key you would give the agent itself.",
  ],
])("shows the warning %s that only this device remembers, above the field", async (warn, text) => {
  // The approval carries it on.
  const steps = opening.map((s) => (s.send ? { ...s, send: { ...s.send, warn } } : s));
  await show(steps, { warn });
  const alert = screen.getByRole("alert");
  expect(alert.textContent).toBe(text);
  expect(alert.compareDocumentPosition(field()!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

it("empties the field when the warning grew, and sends only after another press", async () => {
  const { left, count } = await show([...opening, ...grows]);
  type(KEY);
  await press("Send");
  expect(screen.getByText("Cadenza could not check Studio.")).toBeTruthy();
  expect([field()!.value, count("key-answer"), left()]).toEqual(["", 1, ["key-answer"]]);
  type(KEY);
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  await act(async () => undefined);
  expect(count("key-answer")).toBe(2);
});

it("shows the agent's words below the field, as its own, and nowhere else", async () => {
  await show(opening);
  const { says_agent, says_task, says_why } = JSON.parse(request) as Record<string, string>;
  const said = screen.getByRole("heading", { name: "The agent says" }).parentElement!;
  expect(field()!.compareDocumentPosition(said) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  for (const words of [says_agent, says_task, says_why].filter((w) => w)) {
    expect(said.textContent).toContain(`“${words}”`);
    expect(screen.getByRole("article").textContent!.split(words!)).toHaveLength(2);
  }
});

it.each([
  ["has not compared the words", { paired: false }, "Compare this computer's words on this device first."],
  [
    "can't verify it",
    { refuse: "signature" as const },
    "This request doesn't come from the computer's helper. Nothing can be sent for it.",
  ],
])("a device that %s sees no field and nothing of the request, only the way to the computer", async (_name, how, line) => {
  const { count, onOpenComputer } = await show(opening.slice(0, 1), how);
  expect(screen.getByRole("status").textContent).toBe(line);
  expect(document.querySelector("input")).toBeNull();
  expect(screen.getByRole("article").textContent).not.toMatch(/npmjs|The agent says/);
  // None of the buttons of the list of computers.
  expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual(["Refuse", "Go to this computer"]);
  await press("Go to this computer");
  expect(onOpenComputer).toHaveBeenCalledWith(machine);
  expect(count("key-helper-approve")).toBe(0);
});

it("refuses", async () => {
  const closed = { ...opening[3]!, get: { ...opening[3]!.get, state: "closed", result: "refused" } };
  const { left } = await show([...opening, ...screenSteps("refused"), closed]);
  type(KEY);
  await press("Refuse");
  expect(left()).toEqual([]);
  expect(screen.queryByRole("article")).toBeNull();
});

it("loses what was typed when the page is hidden or left", async () => {
  await show(opening);
  type(KEY);
  const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  await act(async () => void document.dispatchEvent(new Event("visibilitychange")));
  expect(field()!.value).toBe("");
  hidden.mockReturnValue(false);
  type(KEY);
  await act(async () => void window.dispatchEvent(new Event("pagehide")));
  expect(field()!.value).toBe("");
});

it("another request is another card with an empty field, and a closed one is gone", async () => {
  const { view, services } = await show(opening);
  type(KEY);
  const { ServicesProvider } = await import("../../app/services.tsx");
  view.rerender(
    <ServicesProvider value={services}>
      <KeyRequest {...trustingTools()} id="kr_other" onOpenComputer={vi.fn()} />
    </ServicesProvider>,
  );
  await act(async () => undefined);
  expect(document.body.innerHTML).not.toContain(KEY);
  expect(document.querySelector("input")).toBeNull();
});

it("offers another try when the server couldn't be reached", async () => {
  const { network } = await show([...opening, ...opening.slice(1)]);
  type(KEY);
  network.away = true;
  await press("Send");
  expect(screen.getByRole("alert").textContent).toContain("Can't reach the server.");
  expect(document.querySelector("input")).toBeNull();
  network.away = false;
  await press("Try again");
  expect(field()!.value).toBe("");
});

it("sends nothing any more once its page is closed", async () => {
  const { view, count } = await show(opening);
  type(KEY);
  fireEvent.click(screen.getByRole("button", { name: "Send" }));
  view.unmount();
  await act(async () => undefined);
  expect(count("key-answer")).toBe(0);
});
