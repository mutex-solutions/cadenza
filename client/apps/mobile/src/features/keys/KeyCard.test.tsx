import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { AppState } from "react-native";
import { heardFeatures } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { Admin } from "@cadenza/app-transport/keysApi";
import { playSteps, screenSteps, storyValues, type StoryStep } from "@cadenza/key-card/test/stories";
import { trustingTools } from "@cadenza/key-card/test/trusting";
import { fakeKeyPhone } from "../../test/keyPhone";
import { InSource } from "../../test/source";
import { KeyRequest } from "./KeyRequest";
import { phoneWithoutParts, type KeyPhone } from "./phone";

const { account = "", machine = "", id = "", request = "", pair = "", pair_sig = "" } = storyValues;
const { deadline } = JSON.parse(request) as { deadline: number };
const KEY = "npm_made_up_for_this_test";

const whole = screenSteps("a key, from pairing to the end").slice(3);
/** Up to the field: the request, the repeated approval, the request again. */
const opening = whole.slice(0, 4);
const grows = screenSteps("a warning that grows before the key is sent");
/** The request read once more, after the app came back. */
const back = opening.slice(3);

let front: (state: "active" | "inactive" | "background") => void;

/** One request on a phone that compared the computer's words, against a story of the server. */
async function show(steps: StoryStep[], how: { phone?: KeyPhone; warn?: Admin; paired?: boolean } = {}) {
  const tools = trustingTools();
  const row = { account, machine };
  const checked = tools.crypto.checkPair(pair, pair_sig, row);
  if (!checked.ok) throw new Error(checked.why);
  const { public: pub, server, user } = checked.pair;
  const pin = { pub, server, user, name: "Studio", warn: how.warn ?? "no" } as const;
  if (how.paired !== false) await tools.pins.savePin(tools.store, row, pin, "compared");
  const { client: played, left } = playSteps(steps);
  const network = { away: false };
  const call = jest.fn(async (name: string, options?: object) => {
    if (network.away) throw new ApiError("network", "Can't reach the server.", 0);
    return name === "me" ? { owner_id: account } : (played.call as (name: string, options?: object) => Promise<unknown>)(name, options);
  });
  const client = { baseUrl: played.baseUrl, call } as unknown as Client;
  heardFeatures(client, ["agent-keys"]);
  const fake = fakeKeyPhone();
  const onOpenComputer = jest.fn();
  const page = (which: string) => (
    <InSource client={client} serverUrl={played.baseUrl}>
      <KeyRequest {...tools} phone={how.phone ?? fake.phone} id={which} onOpenComputer={onOpenComputer} />
    </InSource>
  );
  const view = await render(page(id));
  await act(async () => undefined);
  const count = (name: string) => call.mock.calls.filter(([called]) => called === name).length;
  return { left, count, onOpenComputer, view, page, fake, network };
}

const field = () => screen.queryByLabelText("npm token");
const type = (value: string) => fireEvent.changeText(field()!, value);
const press = async (name: string) => {
  await fireEvent.press(screen.getByRole("button", { name }));
  await act(async () => undefined);
};
const goes = (state: Parameters<typeof front>[0]) => act(async () => front(state));

beforeEach(() => {
  jest.spyOn(Date, "now").mockReturnValue((deadline - 300) * 1000);
  jest.spyOn(AppState, "addEventListener").mockImplementation((_event, tell) => {
    front = tell as typeof front;
    return { remove: () => undefined } as ReturnType<typeof AppState.addEventListener>;
  });
});
afterEach(() => void jest.restoreAllMocks());

it("says what every request means, takes the key in a hidden field and sends it once", async () => {
  const { left, count, fake } = await show(whole);
  const until = new Date(deadline * 1000).toTimeString().slice(0, 5);
  const use = `Programs and agents on Studio can use this key at registry.npmjs.org until ${until} and see the replies. A reply could contain the key. Use a read-only key.`;
  expect(screen.getByText(use)).toBeTruthy();
  // That line is the web's.
  expect(screen.queryByText(/Whoever runs|Don't type it/)).toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
  expect([fake.asked.length, fake.isHidden()]).toEqual([1, true]);
  expect(field()!.props).toMatchObject({ secureTextEntry: true, autoComplete: "off", autoCorrect: false, importantForAutofill: "no" });
  await type(KEY);
  await press("Send");
  expect([left(), count("key-answer")]).toEqual([[], 1]);
  expect(screen.queryByTestId("key-card")).toBeNull();
  // The card is gone, and gives the screen back.
  expect(fake.isHidden()).toBe(false);
});

it.each<[Admin, string, RegExp]>([
  ["yes", "An agent on Studio can take this key.", /^Agents there run as an administrator/],
  ["unknown", "Cadenza could not check Studio.", /^An agent there may be able to take this key/],
])("shows the warning %s that only this phone remembers", async (warn, title, text) => {
  await show(
    opening.map((s) => (s.send ? { ...s, send: { ...s.send, warn } } : s)),
    { warn },
  );
  expect([screen.getByText(title), screen.getByText(text), field()].every(Boolean)).toBe(true);
});

it("empties the field when the warning grew, and sends only after another press", async () => {
  const { count, left } = await show([...opening, ...grows]);
  await type(KEY);
  await press("Send");
  expect(screen.getByText("Cadenza could not check Studio.")).toBeTruthy();
  expect([field()!.props.value, count("key-answer"), left()]).toEqual(["", 1, ["key-answer"]]);
  await type(KEY);
  await press("Send");
  expect(count("key-answer")).toBe(2);
});

it("shows no field on a phone that can't hide its screen, or is not unlocked", async () => {
  await show(opening, { phone: phoneWithoutParts });
  expect(field()).toBeNull();
  for (const words of [
    "Studio asks to use a key",
    "registry.npmjs.org",
    "This app can't take a key. Answer in a browser, but not on the computer that asks.",
  ])
    expect(screen.getByText(words)).toBeTruthy();
  expect(screen.getByRole("button", { name: "Refuse" })).toBeTruthy();
  await screen.unmount();
  await show(opening.slice(0, 1), { phone: phoneWithoutParts, paired: false });
  expect(screen.getByText("This app can't take a key. Answer in a browser, but not on the computer that asks.")).toBeTruthy();
  await screen.unmount();
  await show([...opening, ...opening.slice(1)], { phone: fakeKeyPhone({ unlock: "cancelled" }).phone });
  expect(field()).toBeNull();
  expect(screen.getByText("Unlock the phone to type a key.")).toBeTruthy();
  await press("Try again");
  expect(field()).toBeNull();
});

it("shows nothing of the card while the app is not in front, and asks for the unlock again", async () => {
  const { fake } = await show([...opening, ...back]);
  await type(KEY);
  await goes("inactive");
  expect(screen.getByTestId("key-cover")).toBeTruthy();
  expect(JSON.stringify(screen.toJSON())).not.toMatch(/npm|Studio/);
  await goes("background");
  expect(fake.asked).toHaveLength(1);
  await goes("active");
  await act(async () => undefined);
  expect([field()!.props.value, fake.asked.length, fake.isHidden()]).toEqual(["", 2, true]);
});

it("a phone that has not compared the words sees only the way to the computer", async () => {
  const { count, onOpenComputer } = await show(opening.slice(0, 1), { paired: false });
  expect(field()).toBeNull();
  expect(screen.queryByText(/npmjs|The agent says/)).toBeNull();
  expect(screen.getAllByRole("button").map((b) => b.props.accessibilityLabel ?? "link")).toEqual(["Refuse", "link"]);
  await press("Go to this computer");
  expect(onOpenComputer).toHaveBeenCalledWith(machine);
  expect(count("key-helper-approve")).toBe(0);
});

it("refuses", async () => {
  const closed = { ...back[0]!, get: { ...back[0]!.get, state: "closed", result: "refused" } };
  const { left } = await show([...opening, ...screenSteps("refused"), closed]);
  await press("Refuse");
  expect(left()).toEqual([]);
  expect(screen.queryByTestId("key-card")).toBeNull();
});

it("says when it can't tell whether the key was sent, and then only reads", async () => {
  const { network, count } = await show([...opening, ...back]);
  await type(KEY);
  network.away = true;
  await press("Send");
  expect(screen.getByText("Couldn't check whether it was sent.")).toBeTruthy();
  expect([field(), screen.queryByRole("button", { name: "Refuse" })]).toEqual([null, null]);
  network.away = false;
  await press("Check again");
  expect([field()!.props.value, count("key-answer")]).toEqual(["", 1]);
  expect(screen.getByText("The key didn't arrive. Type it again.")).toBeTruthy();
});

it("offers no Refuse once the request's time is over", async () => {
  jest.spyOn(Date, "now").mockReturnValue((deadline + 1) * 1000);
  const { count } = await show(opening.slice(0, 1));
  expect(screen.getByText("The time for this request is over, or the computer's clock is wrong.")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Refuse" })).toBeNull();
  expect(count("key-refuse")).toBe(0);
});

it("another request is another card with an empty field", async () => {
  const { view, page } = await show(opening);
  await type(KEY);
  await view.rerender(page("kr_other"));
  await act(async () => undefined);
  expect(JSON.stringify(screen.toJSON()) ?? "").not.toContain(KEY);
  expect(field()).toBeNull();
});

it("shows the card when the app came to the front while it was drawn", async () => {
  const { currentState } = AppState;
  AppState.currentState = "background";
  jest.spyOn(AppState, "addEventListener").mockImplementation(() => {
    AppState.currentState = "active";
    return { remove: () => undefined } as ReturnType<typeof AppState.addEventListener>;
  });
  try {
    const { fake } = await show(opening);
    expect([screen.queryByTestId("key-cover"), !!field(), fake.asked.length]).toEqual([null, true, 1]);
  } finally {
    AppState.currentState = currentState;
  }
});
