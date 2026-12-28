/** The screens as the phone app has them, with the real checks and its secure store, against the recorded talks of a server. */
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { AppState } from "react-native";
import { heardFeatures } from "@cadenza/app-state";
import { stopLine } from "@cadenza/app-state/keys/card";
import type { Client } from "@cadenza/app-transport";
import { keyPins } from "@cadenza/key-card";
import { keyCrypto } from "@cadenza/key-card/seal";
import { formsIn, keyIn, openSealed } from "@cadenza/key-card/test/helper";
import { examplePin, lies, playSteps, screenSteps, storyNames, storyValues, type StoryStep } from "@cadenza/key-card/test/stories";
import { STORE_KEYS } from "../../lib/storeKeys";
import { fakeKeyPhone } from "../../test/keyPhone";
import { noteMocks } from "../../test/noteMocks";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { KeyRequest } from "./KeyRequest";
import { KeySettings } from "./KeySettings";
import { KeysScreen } from "./KeysScreen";
import { cryptoWithoutParts } from "./phone";
import { phonePins } from "./pinStore";

const mockTouched: string[] = [];
const mockFails: { read?: Error; write?: Error } = {};
jest.mock("../../native/secureStore", () => {
  const { secureStore } = jest.requireActual<typeof import("../../test/noteMocks")>("../../test/noteMocks").secureStoreModule;
  return {
    secureStore: {
      ...secureStore,
      getItemAsync: async (k: string) => (
        mockTouched.push(k),
        mockFails.read ? Promise.reject(mockFails.read) : secureStore.getItemAsync(k)
      ),
      setItemAsync: async (k: string, v: string) => (
        mockTouched.push(k),
        mockFails.write ? Promise.reject(mockFails.write) : secureStore.setItemAsync(k, v)
      ),
    },
  };
});

const { account = "", machine = "", id = "", request = "" } = storyValues;
const { deadline } = JSON.parse(request) as { deadline: number };
const KEY = "npm_made_up_for_this_test";
const place = { account, machine };
const NAME = `cadenza.key-pin.${account}.${machine}`;
const HIDING = "This app can't take a key. Answer in a browser, but not on the computer that asks.";

const compared = (over: Partial<ReturnType<typeof examplePin>> = {}) =>
  keyPins.savePin(phonePins, place, { ...examplePin(), ...over }, "compared");
const settle = () => act(async () => void (await new Promise((done) => setTimeout(done, 30))));

interface How {
  /** A tapped notification is about this request. */
  request?: string;
  machine?: string;
  /** Who the server says is signed in. */
  me?: string;
  /** With a phone that has the parts it lacks today: the request alone, and the sealing that comes with them. */
  withParts?: ReturnType<typeof fakeKeyPhone>;
}

async function open(steps: readonly StoryStep[], { me = account, withParts, ...at }: How = {}) {
  const { client: played, left } = playSteps(steps);
  const sent: unknown[] = [];
  const call = async (name: string, options?: { body?: unknown }) => {
    if (options?.body) sent.push(options.body);
    return name === "me" ? { owner_id: me } : (played.call as (name: string, options?: object) => Promise<unknown>)(name, options);
  };
  const client = { baseUrl: played.baseUrl, call } as unknown as Client;
  heardFeatures(client, ["agent-keys"]);
  const { Wrapper } = shellOf([]);
  const tools = { crypto: keyCrypto, pins: keyPins, store: phonePins };
  await render(
    <Wrapper>
      <InSource client={client} serverUrl={played.baseUrl}>
        {withParts ? (
          <KeyRequest {...tools} phone={withParts.phone} id={at.request ?? id} onOpenComputer={() => undefined} />
        ) : (
          <KeySettings {...at} onBack={() => undefined} />
        )}
      </InSource>
    </Wrapper>,
  );
  await settle();
  return { left, sent };
}

const press = async (name: string | RegExp) => {
  await fireEvent.press(screen.getByRole("button", { name }));
  await settle();
};
const field = () => screen.queryByLabelText("npm token");
const send = async () => {
  await fireEvent.changeText(field()!, KEY);
  await press("Send");
};
const all = () => JSON.stringify(screen.toJSON());

const whole = screenSteps("a key, from pairing to the end");
const opening = whole.slice(3, 7);
const ended = whole.at(-1)!;
const row = (over: object): StoryStep => ({ ...opening[0]!, get: { ...opening[0]!.get, ...over } });

beforeEach(() => {
  noteMocks.reset();
  delete mockFails.read;
  delete mockFails.write;
  jest.spyOn(Date, "now").mockReturnValue((deadline - 300) * 1000);
});
afterEach(() => void jest.restoreAllMocks());

describe("the recorded talks", () => {
  it("are all played here", () => {
    const played = ["a key", "refused", "stopped", "a warning", "blocked", "what is not", "messages"];
    expect(storyNames.map((name) => played.find((p) => name.startsWith(p)))).toEqual(played);
  });

  it("a key, from pairing on: words, approval, card, and no field on today's phone", async () => {
    const { left, sent } = await open(whole.slice(0, 7));
    await press(/Studio/);
    await press("Compare words");
    for (const word of ["split", "planet", "mind", "wheat", "list", "neither", "solution", "vast"])
      expect(screen.getByText(new RegExp(`\\b${word}$`))).toBeTruthy();
    expect(noteMocks.flags.has(NAME)).toBe(false);
    await press("Allow requests from Studio");
    expect(await keyPins.readPin(phonePins, place)).toEqual(examplePin());
    expect(noteMocks.flags.get(STORE_KEYS.keyPins)).toBe(JSON.stringify([NAME]));
    await fireEvent.press(screen.getByRole("tab", { name: "History" }));
    await settle();
    await press(/registry\.npmjs\.org/);
    expect(left()).toEqual([]);
    expect(screen.getByText(HIDING)).toBeTruthy();
    expect([field(), sent.some((b) => "sealed" in (b as object))]).toEqual([null, false]);
  });

  it("a key, to the end, on a phone that has the parts", async () => {
    await compared();
    const { left, sent } = await open(whole.slice(3), { withParts: fakeKeyPhone() });
    await send();
    expect(left()).toEqual([]);
    expect(screen.getByText("Ended")).toBeTruthy();
    const { sealed } = sent.at(-1) as { sealed: string };
    expect(sealed).toMatch(/^[\w-]{2880}$/);
    expect([storyValues.sealed, storyValues.sealed_2]).not.toContain(sealed);
    expect(formsIn(JSON.stringify([sent, [...noteMocks.flags]]) + all(), KEY)).toEqual([]);
    expect(keyIn(await openSealed(sealed))).toBe(KEY);
  });

  it("refused, on today's phone", async () => {
    await compared();
    const steps = [...opening, ...screenSteps("refused"), row({ state: "closed", result: "refused" })];
    const { left } = await open(steps, { request: id });
    await press("Refuse");
    expect([left(), !!screen.getByText("Refused")]).toEqual([[], true]);
  });

  it("stopped during use, on today's phone", async () => {
    await compared();
    const stops = screenSteps("stopped during use").slice(-1);
    const { left } = await open([row({ state: "live" }), ...stops, row({ state: "stopping" })], { request: id });
    await press("Stop");
    expect([left(), !!screen.getByText("Stopping")]).toEqual([[], true]);
  });

  it("a warning that grows before the key is sent: shown, kept, and sent only after another press", async () => {
    await compared();
    const steps = [...opening, ...screenSteps("a warning that grows before the key is sent"), ended];
    const { left } = await open(steps, { withParts: fakeKeyPhone() });
    await send();
    expect(screen.getByText("Cadenza could not check Studio.")).toBeTruthy();
    expect([field()!.props.value, left()]).toEqual(["", ["key-answer", "key-request"]]);
    expect((await keyPins.readPin(phonePins, place))?.warn).toBe("unknown");
    await send();
    expect(left()).toEqual([]);
  });

  it("paired again: allowed without the words a second time", async () => {
    await compared();
    const [block, blocked, again, , pending] = screenSteps("blocked, allowed again, removed and paired again");
    const [, list, approve] = opening;
    const { left } = await open([list!, approve!, block!, blocked!, again!], { machine });
    await press("Block requests from Studio");
    await press("Allow requests from Studio again");
    expect(left()).toEqual([]);
    await screen.unmount();
    await open([pending!], { machine });
    expect(screen.getByRole("button", { name: "Allow requests from Studio" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Compare words" })).toBeNull();
  });

  it("what is not there shows nothing, and what waits after it opens", async () => {
    await compared();
    const missing = await open(screenSteps("what is not signed, or not there"), { request: id });
    expect([missing.left(), screen.queryByTestId("key-card"), screen.queryByTestId("key-receipt")]).toEqual([[], null, null]);
    await screen.unmount();
    const waits = await open([...screenSteps("messages the server cannot read"), ...opening.slice(1)], { request: id });
    expect([waits.left(), !!screen.getByText(HIDING)]).toEqual([[], true]);
  });
});

describe("a server that lies", () => {
  // With the parts, so that only the check of the request stands between the server and a field.
  it.each(lies)("gets no key with %s", async (_name, over, why) => {
    await compared();
    const steps = why === "changed" ? [row(over), row(over)] : [row(over)];
    const fake = fakeKeyPhone();
    const { left, sent } = await open(steps, { withParts: fake });
    expect(screen.getByText(stopLine(why, why === "not-paired" ? undefined : "Studio"))).toBeTruthy();
    expect([left(), sent, field(), fake.asked]).toEqual([[], [], null, []]);
    expect(all()).not.toMatch(/npmjs|Hurry|The agent says/);
  });
});

describe("what the phone keeps", () => {
  it("shows no field when it can't be read, says why, and works once it can", async () => {
    await compared();
    mockFails.read = new Error("the phone's own words");
    await open(opening, { withParts: fakeKeyPhone() });
    expect([field(), !!screen.getByRole("button", { name: "Try again" })]).toEqual([null, true]);
    delete mockFails.read;
    await press("Try again");
    expect(field()).toBeTruthy();
  });

  it("allows nothing when it can't keep the words, and shows no field for a warning it can't keep", async () => {
    mockFails.write = new Error("full");
    const pairing = await open([whole[0]!], { machine });
    await press("Compare words");
    await press("Allow requests from Studio");
    expect([pairing.sent, noteMocks.flags.size]).toEqual([[], 0]);
    await screen.unmount();
    delete mockFails.write;
    await compared();
    mockFails.write = new Error("full");
    const { sent } = await open([row({ warned: "yes" })], { withParts: fakeKeyPhone() });
    expect([field(), sent]).toEqual([null, []]);
  });

  it("sends nothing once it is gone, or another helper stands there", async () => {
    const other = { ...examplePin(), pub: examplePin().pub.map((b) => b ^ 1), name: "Desk" };
    const changes: [() => unknown, string][] = [
      [() => noteMocks.flags.clear(), stopLine("not-paired")],
      [() => keyPins.savePin(phonePins, place, other, "compared"), stopLine("changed", "Desk")],
    ];
    for (const [change, line] of changes) {
      await compared();
      const { sent } = await open(opening, { withParts: fakeKeyPhone() });
      const before = sent.length;
      await change();
      await send();
      expect([!!screen.getByText(line), field(), sent.length]).toEqual([true, null, before]);
      await screen.unmount();
    }
  });

  it("outlasts a sign-out for the same person, and shows another one on this phone neither a field nor the name", async () => {
    await compared({ name: "Lan's studio" });
    await open([opening[0]!], { me: "o_other", withParts: fakeKeyPhone() });
    expect([!!screen.getByText(stopLine("not-paired")), field()]).toEqual([true, null]);
    expect(all()).not.toMatch(/Lan's studio|npmjs/);
    await screen.unmount();
    await open([whole[0]!], { me: "o_other" });
    expect(all()).not.toContain("Lan's studio");
    await screen.unmount();
    await open(opening, { withParts: fakeKeyPhone() });
    expect(all()).toContain("Lan's studio");
    expect(field()).toBeTruthy();
  });
});

describe("today's phone", () => {
  it("checks what a helper signed as the web does, and seals nothing", async () => {
    const { checkRequest, checkPair } = keyCrypto;
    expect(cryptoWithoutParts).toMatchObject({ checkRequest, checkPair });
    await expect(cryptoWithoutParts.sealAnswer(request, [KEY])).rejects.toThrow("this phone seals no key");
  });

  it("takes the first tap on a button while the keyboard is up", async () => {
    await open([{ ...whole[0]!, get: { helpers: [] } }]);
    expect(screen.getByTestId("agent-keys-scroll").props.keyboardShouldPersistTaps).toBe("handled");
  });

  it.each(["background", "inactive"] as const)("a card opened while the app is %s shows nothing and asks for no unlock", async (state) => {
    await compared();
    const { currentState } = AppState;
    let tell: (state: string) => void = () => undefined;
    jest.spyOn(AppState, "addEventListener").mockImplementation((_event, f) => {
      tell = f as typeof tell;
      return { remove: () => undefined } as ReturnType<typeof AppState.addEventListener>;
    });
    AppState.currentState = state;
    try {
      const fake = fakeKeyPhone();
      await open([...opening, ...opening.slice(3)], { withParts: fake });
      expect([!!screen.getByTestId("key-cover"), fake.asked]).toEqual([true, []]);
      expect(all()).not.toMatch(/npm|Studio/);
      await act(async () => tell("active"));
      await settle();
      expect([field()?.props.value, fake.asked.length]).toEqual(["", 1]);
    } finally {
      AppState.currentState = currentState;
    }
  });
});

it.each([
  ["has them switched off", "https://cadenza.example", ["share"]],
  ["is an older one", "https://cadenza.example", undefined],
  ["has no HTTPS", "http://cadenza.example", ["agent-keys"]],
])("a server that %s is asked nothing about keys, and nothing kept of them is read or written", async (_name, serverUrl, features) => {
  await compared();
  mockTouched.length = 0;
  const { client, call } = fakeClient({ version: { features } });
  const { Wrapper } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client} serverUrl={serverUrl}>
        <KeysScreen request={id} onBack={() => undefined} />
      </InSource>
    </Wrapper>,
  );
  await settle();
  expect(screen.queryByTestId("agent-keys")).toBeNull();
  expect([mockTouched, call.mock.calls.map(([name]) => name)]).toEqual([[], ["version"]]);
});
