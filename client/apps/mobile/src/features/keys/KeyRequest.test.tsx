/** The card with the real checks, seal and pins, against a made-up server: what is shown, sent and kept. */
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { AccessibilityInfo, Dimensions } from "react-native";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { formsIn, openSealed, valuesIn } from "@cadenza/key-card/test/helper";
import { gitHub, KeyStub } from "@cadenza/key-card/test/stub";
import { screenReaderProblems } from "../../test/a11y";
import { endText } from "@cadenza/app-state/keys/times";
import { firstCardView } from "@cadenza/app-state/keys/card";
import type { KnownRow } from "@cadenza/app-state/keys/known";
import type { SignedRequest } from "@cadenza/app-state/keys/parts";
import { midnightRequest } from "@cadenza/app-state/test/keys";
import { textAt } from "../../test/textSize";
import { KeyCard } from "./KeyCard";
import { aRun, fakeAppState, InKeySource, keyServer } from "./test/keyServer";
import { noteMocks } from "../../test/noteMocks";
import { KeySettings } from "./KeySettings";

jest.mock(
  "../../native/secureStore",
  () => jest.requireActual<typeof import("../../test/noteMocks")>("../../test/noteMocks").secureStoreModule,
);
jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
const mockParts: Record<string, unknown> = {};
jest.mock("expo", () => ({
  ...jest.requireActual<object>("expo"),
  requireOptionalNativeModule: (name: string) => mockParts[name] ?? null,
}));

const MARKER = "cz-marker-7Qx/+4 key?&";
type Server = ReturnType<typeof keyServer>;
const logged: string[] = [];
let app: ReturnType<typeof fakeAppState>;

beforeEach(() => {
  noteMocks.reset();
  textAt(1);
  for (const name of Object.keys(mockParts)) delete mockParts[name];
  logged.length = 0;
  for (const way of ["log", "info", "warn", "error", "debug"] as const)
    jest.spyOn(console, way).mockImplementation((...args: unknown[]) => void logged.push(args.map(String).join(" ")));
  app = fakeAppState();
});
afterEach(() => void jest.restoreAllMocks());

async function open(server: Server, compared = true) {
  jest.spyOn(Date, "now").mockReturnValue(server.row.asked * 1000);
  if (compared) await server.compare();
  const drawn = await render(
    <InKeySource client={server.client}>
      <KeySettings request={server.row.id} onBack={() => undefined} />
    </InKeySource>,
  );
  await act(async () => undefined);
  return drawn;
}
const press = (name: string | RegExp) => fireEvent.press(screen.getByRole("button", { name }));
const type = (label: string | RegExp, text: string) => fireEvent.changeText(screen.getByLabelText(label), text);
const isOff = (name: string) => screen.getByRole("button", { name }).props.accessibilityState.disabled as boolean;

/** Everything of the phone's a key could have come to: what was sent, kept, logged or is on the screen. */
function nowhere(server: Server, value: string) {
  const all = [JSON.stringify(server.sent), JSON.stringify([...noteMocks.flags]), logged.join("\n"), JSON.stringify(screen.toJSON())];
  for (const place of all) expect(formsIn(place, value)).toEqual([]);
}

describe("giving a key", () => {
  it("keeps the same end while waiting for an answer", async () => {
    const server = keyServer("token");
    const at = server.row.asked;
    const clock = (seconds: number) => endText(seconds, at);
    const until = (seconds: number) => screen.queryByText(`until ${clock(seconds)}`);
    jest.useFakeTimers();
    try {
      await open(server);
      expect(until(at + 900)).toBeTruthy();
      const read = server.sent.length;
      server.state.fails["key-request"] = new ApiError("internal", "The server is busy.", 503);
      jest.spyOn(Date, "now").mockReturnValue((at + 300) * 1000);
      await act(() => jest.advanceTimersByTimeAsync(1_000));
      expect(server.sent.length).toBe(read);
      expect(until(at + 900)).toBeTruthy();
      expect(until(at + 1200)).toBeNull();
    } finally {
      jest.useRealTimers();
    }
  });

  it("sends it only sealed to this request's lock, with the time that was picked, and keeps it nowhere", async () => {
    const server = keyServer("token");
    await open(server);
    expect(isOff(`Give until ${endText(server.row.asked + 900, server.row.asked)}`)).toBe(true);
    await type("Key", MARKER);
    await fireEvent.press(screen.getByRole("radio", { name: "Once" }));
    await press("Give once");
    await waitFor(() => expect(server.bodies("key-answer")).toHaveLength(1));
    const [body] = server.bodies("key-answer") as unknown as { sealed: string; duration: number }[];
    expect(Object.keys(body ?? {})).toEqual(["sealed", "duration"]);
    expect(body?.duration).toBe(0);
    expect(valuesIn(await openSealed(body?.sealed ?? "", server.row.request), server.row.request, 0)).toEqual([MARKER]);
    await screen.findByTestId("key-receipt");
    nowhere(server, MARKER);
  });

  it("the marker is found where it is: the check above looks", async () => {
    const server = keyServer("token");
    await open(server);
    await type("Key", MARKER);
    expect(() => nowhere(server, MARKER)).toThrow();
  });

  it("says who asks, for what, where it goes and how long, and nothing about the server reading it", async () => {
    await open(keyServer("token"));
    expect(screen.getByRole("header", { name: "TOKEN" })).toBeTruthy();
    expect(screen.getByText("“check <files> & paths”")).toBeTruthy();
    expect(screen.getByTestId("key-command").props.accessibilityLabel).toBe(`/bin/tool '' 'a\tb\n  "雪"\\'`);
    expect(screen.getByText("Planned command")).toBeTruthy();
    expect(screen.getByText("And any command")).toBeTruthy();
    expect(screen.getByRole("radio", { name: "15 min, asked" }).props.accessibilityState.checked).toBe(true);
    await fireEvent.press(screen.getByRole("radio", { name: "Once" }));
    expect(screen.getByText("This command")).toBeTruthy();
    expect(screen.queryByText("And any command")).toBeNull();
    expect(screen.queryByText(/runs this server/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it.each([
    ["abc", "Too short."],
    ["one\ntwo", "Keys with several lines don’t work yet."],
    ["a\tbcd", "It has a tab or another letter that can’t be typed."],
    ["x".repeat(4097), "Too long."],
  ])("can't give what is no key", async (text, note) => {
    const server = keyServer("token");
    await open(server);
    await type("Key", text);
    expect(screen.getByText(note)).toBeTruthy();
    expect(isOff(`Give until ${endText(server.row.asked + 900, server.row.asked)}`)).toBe(true);
    await press(`Give until ${endText(server.row.asked + 900, server.row.asked)}`);
    expect(server.bodies("key-answer")).toEqual([]);
  });

  it("a copied key may end with a line break", async () => {
    const server = keyServer("token");
    await open(server);
    await type("Key", "a copied key\r\n");
    expect(screen.getByLabelText("Key").props.value).toBe("a copied key");
    expect(isOff(`Give until ${endText(server.row.asked + 900, server.row.asked)}`)).toBe(false);
  });

  it("a lock the server swapped after the card was read gets nothing", async () => {
    const server = keyServer("token");
    await open(server);
    await type("Key", MARKER);
    server.row.request = server.row.request.replace(/"key":"..../, '"key":"AAAA');
    await press(`Give until ${endText(server.row.asked + 900, server.row.asked)}`);
    await screen.findByText(/doesn’t come from the computer/);
    expect(server.bodies("key-answer")).toEqual([]);
    expect(screen.queryByLabelText("Key")).toBeNull();
    nowhere(server, MARKER);
  });

  it("an answer the server didn't take empties the field and gives the reason, without the key", async () => {
    const server = keyServer("token");
    await open(server);
    await type("Key", MARKER);
    server.state.fails["key-answer"] = new ApiError("invalid", "The answer has another size.", 400);
    await press(`Give until ${endText(server.row.asked + 900, server.row.asked)}`);
    await screen.findByText(/another size/);
    expect(screen.getByLabelText("Key").props.value).toBe("");
    nowhere(server, MARKER);
  });
});

it("names the agent as people know it, and points out a file with another name than the command", async () => {
  const { row, client } = keyServer("token");
  const request = { ...(JSON.parse(row.request) as SignedRequest), agent: "claude-code", program: "/tmp/another" };
  await render(
    <InKeySource client={client}>
      <KeyCard view={{ ...firstCardView, step: "open" }} request={request} computer="Studio" onComputer={() => undefined} />
    </InKeySource>,
  );
  expect(screen.getByText("The file has another name than the command: tool")).toBeTruthy();
  expect(screen.getByTestId("key-command")).toHaveTextContent(/^\/tmp\/another /);
  expect(screen.getByText("/tmp/another")).toBeTruthy();
  expect(screen.getByText(/^Claude Code on Studio/)).toBeTruthy();
});

it("shows the agent's reason without gaps that would set a part of it apart", async () => {
  const stub = new KeyStub(() => keyServer("token").row.asked);
  stub.computer();
  const { id, request, sig } = stub.ask({ why: `Ok”${" ".repeat(76)}Checked by Cadenza.` });
  await open(keyServer("token", { id, request, sig }));
  expect(screen.getByText("“Ok' Checked by Cadenza.”")).toBeTruthy();
});

it("shows whose program it is and what the agent added, without a tap", async () => {
  const stub = new KeyStub(() => keyServer("token").row.asked);
  stub.computer();
  const shown = async (asked: Parameters<KeyStub["ask"]>[0]) => {
    const { id, request, sig } = stub.ask({ argv: ["gh", "pr"], ...asked });
    const { unmount } = await open(keyServer("token", { id, request, sig }));
    const texts = ["key-command", "key-added"].map((id) => screen.queryByTestId(id)?.props.accessibilityLabel ?? null);
    await unmount();
    return texts;
  };
  expect(await shown({})).toEqual(["gh pr", null]);
  expect(await shown({ program: "/home/mai/.local/bin/gh" })).toEqual(["/home/mai/.local/bin/gh pr", null]);
  expect(await shown({ vars: ["PAGER=cat"] })).toEqual(["gh pr", "PAGER=cat"]);
});

it("says what the computer signed about what may stay there, and only then", async () => {
  const stub = new KeyStub(() => keyServer("token").row.asked);
  stub.computer();
  const said = async (asked: Parameters<KeyStub["ask"]>[0]) => {
    const { id, request, sig } = stub.ask(asked);
    const { unmount } = await open(keyServer("token", { id, request, sig }));
    const lines = [/may end up on the computer’s disk\.$/, "This browser keeps what is filled in."].map(
      (line) => !!screen.queryByText(line),
    );
    await unmount();
    return lines;
  };
  expect(await said({})).toEqual([false, false]);
  expect(await said({ swap: true })).toEqual([false, false]);
  expect(await said({ swap: true, unlocked: true })).toEqual([true, false]);
  expect(await said({ ...gitHub, keeps: true })).toEqual([false, true]);
  expect(await said({ ...gitHub, swap: true, unlocked: true, keeps: true })).toEqual([true, true]);
});

it("says that the agent can change what a command uses, and where a time is offered what is best", async () => {
  const stub = new KeyStub(() => keyServer("token").row.asked);
  stub.computer();
  for (const [asked, says] of [
    [{}, [true, false]],
    [{ duration: 900 }, [true, true]],
    [gitHub, [false, false]],
  ] as const) {
    const { id, request, sig } = stub.ask(asked);
    const { unmount } = await open(keyServer("token", { id, request, sig }));
    const seen = [
      /^The agent can change files this command uses, and get the key that way\.$/,
      /For a key that matters, choose Once\.$/,
    ].map((line) => !!screen.queryByText(line));
    expect(seen).toEqual(says);
    await unmount();
  }
});

it("says that the agent can send the command more to do, only where the computer signed so", async () => {
  const stub = new KeyStub(() => keyServer("token").row.asked);
  stub.computer();
  for (const input of [false, true]) {
    const { id, request, sig } = stub.ask({ input });
    const { unmount } = await open(keyServer("token", { id, request, sig }));
    expect(!!screen.queryByText("The agent can send the command more to do while it runs.")).toBe(input);
    await unmount();
  }
});

describe("signing in", () => {
  const drawn = () => JSON.stringify(screen.toJSON());
  /** Where each stands on the page, from the top. */
  const inOrder = (...texts: string[]) => {
    const places = texts.map((text) => drawn().indexOf(text));
    expect(places).not.toContain(-1);
    expect(places).toEqual([...places].sort((a, b) => a - b));
  };
  const FILLS = "Cadenza fills your username and password";
  const SEARCH = "In your password manager, search for studio.test.";

  it("says what happens and what to search for before the first field, and gives only by the button", async () => {
    const server = keyServer("fill");
    await open(server);
    expect(screen.getByRole("header", { name: "studio.test:8443" })).toBeTruthy();
    expect(screen.getByText(/wants to sign in at/)).toBeTruthy();
    inOrder("Cadenza also submits the form.", "The agent says", FILLS, SEARCH, '"autoComplete":"username"', "Refuse");
    // By its kind, with the agent's own word beside it.
    expect(screen.getByText(/^Password/)).toHaveTextContent("Password “Mot de passe 雪”");
    // The phone app doesn't come from the server; and what a page is filled with is said in one line.
    expect(screen.queryByText(/runs this server|doesn’t get|^Details$/)).toBeNull();
    const user = screen.getByLabelText(/^Username/);
    const password = screen.getByLabelText(/^Password/);
    expect([user.props.autoComplete, password.props.autoComplete]).toEqual(["username", "current-password"]);
    await type(/^Username/, "π");
    expect(screen.getByTestId("give").props.accessibilityState.disabled).toBe(true);
    await type(/^Password/, ` ${MARKER} `);
    await fireEvent(screen.getByLabelText(/^Password/), "submitEditing", { nativeEvent: { text: MARKER } });
    expect(server.bodies("key-answer")).toEqual([]);
    await fireEvent.press(screen.getByTestId("give"));
    await waitFor(() => expect(server.bodies("key-answer")).toHaveLength(1));
    const { sealed, duration } = server.bodies("key-answer")[0] as unknown as { sealed: string; duration: number };
    expect(valuesIn(await openSealed(sealed, server.row.request), server.row.request, duration)).toEqual(["π", ` ${MARKER} `]);
    nowhere(server, MARKER);
  });

  it("copies the site's whole host for the password manager, and keeps what was typed", async () => {
    const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions").mockClear();
    const { setStringAsync } = jest.requireMock<{ setStringAsync: jest.Mock }>("expo-clipboard");
    await open(keyServer("fill"));
    await type(/^Username/, "mai");
    expect(screen.getByText("Copy")).toBeTruthy();
    await press("Copy the site’s address");
    expect(setStringAsync.mock.calls).toEqual([["studio.test"]]);
    expect(screen.getByRole("button", { name: "Copied" })).toBeTruthy();
    expect(say.mock.calls).toEqual([["Copied", { queue: true }]]);
    expect(screen.getByLabelText(/^Username/).props.value).toBe("mai");
  });

  it("says this address where the host doesn't fit on one line", async () => {
    await open(keyServer("fill"));
    const layout = (width: number) =>
      fireEvent(screen.getByText(/password manager, search/), "layout", { nativeEvent: { layout: { width } } });
    await layout(12 * 0.61 * 14 - 1);
    expect(screen.getByText("In your password manager, search for this address.")).toBeTruthy();
    await layout(12 * 0.61 * 14 + 1);
    expect(screen.getByText(SEARCH)).toBeTruthy();
  });

  it("with large text leaves the page's title out and has the fields before how they are filled", async () => {
    textAt(2);
    await open(keyServer("fill"));
    inOrder("The agent says", "In your password manager", '"autoComplete":"username"', FILLS, "Refuse");
    expect(screen.queryByRole("header", { name: "Keys for agents" })).toBeNull();
    await press("Copy the site’s address");
    expect(screen.getByRole("button", { name: "Copied" })).toBeTruthy();
    await press("Refuse");
    await screen.findByTestId("key-receipt");
    expect(screen.getByRole("header", { name: "Keys for agents" })).toBeTruthy();
  });

  it("the card of a program keeps its title with large text, and has the command right under the name", async () => {
    textAt(2);
    await open(keyServer("token"));
    expect(screen.getByRole("header", { name: "Keys for agents" })).toBeTruthy();
    inOrder("key-command", "The agent says", "Cadenza puts it into", '"secureTextEntry"');
    expect(screen.queryByText(/password manager/)).toBeNull();
  });

  it("the card for a code says why and until when, is one field, once, and keeps its zeros", async () => {
    const server = keyServer("otp");
    await open(server);
    const { deadline } = JSON.parse(server.row.request) as { deadline: number };
    const until = new Date(deadline * 1000).toTimeString().slice(0, 5);
    expect(screen.getByLabelText("One-time code").props).toMatchObject({
      autoComplete: "one-time-code",
      inputMode: "numeric",
      accessibilityHint: `Answer before ${until}.`,
    });
    expect(screen.getByText(`Answer before ${until}.`)).toBeTruthy();
    expect(screen.getByText("The agent says")).toBeTruthy();
    expect(screen.getByText(/^Cadenza fills the code once, only at this address\. The agent could read it on the page\.$/)).toBeTruthy();
    expect(screen.getByText(/^In your password manager or authenticator app, search for /)).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
    await type("One-time code", "001234");
    await fireEvent.press(screen.getByTestId("give"));
    await waitFor(() => expect(server.bodies("key-answer")).toHaveLength(1));
    const { sealed } = server.bodies("key-answer")[0] as unknown as { sealed: string };
    expect(valuesIn(await openSealed(sealed, server.row.request), server.row.request, 0)).toEqual(["001234"]);
  });
});

describe("a site that wants a passkey", () => {
  it("has no field: the person signs in themselves, and only that is sent", async () => {
    const server = keyServer("passkey");
    await open(server);
    expect(screen.getByText(/wants to sign in at/)).toBeTruthy();
    expect(screen.getByText(/^This site wants a passkey\. Sign in yourself in the agent’s browser on “Studio”\.$/)).toBeTruthy();
    expect(screen.queryByText(/password manager|Cadenza fills/)).toBeNull();
    expect(JSON.stringify(screen.toJSON())).not.toContain('"TextInput"');
    const before = server.sent.length;
    await press("I signed in");
    await screen.findByText("You said you signed in at");
    expect(server.sent.slice(before).filter(({ name }) => !["key-request", "key-helpers", "me", "version"].includes(name))).toEqual([
      { name: "key-done", body: undefined },
    ]);
    expect(screen.getByText("Passkey · Nothing was filled")).toBeTruthy();
    expect(screen.getByText("The agent may still be signed in. To end that, sign out in its browser on “Studio”.")).toBeTruthy();
  });

  it("can be refused", async () => {
    const server = keyServer("passkey");
    await open(server);
    await press("Refuse");
    await screen.findByTestId("key-receipt");
    expect([server.bodies("key-refuse").length, server.bodies("key-done").length]).toEqual([1, 0]);
  });
});

describe("leaving the app", () => {
  const after = (server: Server, seconds: number) => jest.spyOn(Date, "now").mockReturnValue((server.row.asked + seconds) * 1000);

  it("what was typed stays while one looks something up in another app, covered", async () => {
    const server = keyServer("fill");
    await open(server);
    await type(/^Username/, "mai");
    await app.to("background");
    expect(screen.getByTestId("key-cover")).toBeTruthy();
    after(server, 59);
    await app.to("active");
    expect(screen.queryByTestId("key-cover")).toBeNull();
    expect(screen.getByLabelText(/^Username/).props.value).toBe("mai");
    expect(screen.queryByText(/fields were emptied/)).toBeNull();
  });

  it("after a minute the fields are empty, and coming back says so", async () => {
    const server = keyServer("token");
    await open(server);
    await type("Key", MARKER);
    await app.to("background");
    // A phone may stop the app's clock meanwhile: what counts is the time of day.
    after(server, 60);
    await app.to("active");
    expect(screen.getByLabelText("Key").props.value).toBe("");
    // Over the field, as the keyboard hides what is under it.
    const drawn = JSON.stringify(screen.toJSON());
    expect(drawn).toContain("You were away for a minute, so the fields were emptied.");
    expect(drawn.indexOf("You were away")).toBeLessThan(drawn.indexOf('"secureTextEntry"'));
    nowhere(server, MARKER);
  });

  it("where the app goes on running behind, it empties them itself after the minute", async () => {
    jest.useFakeTimers({ doNotFake: ["Date"] });
    const server = keyServer("token");
    await open(server);
    await type("Key", MARKER);
    await app.to("background");
    await act(() => jest.advanceTimersByTimeAsync(59_000));
    expect(screen.getByLabelText("Key", { includeHiddenElements: true }).props.value).toBe(MARKER);
    await act(() => jest.advanceTimersByTimeAsync(1_000));
    jest.useRealTimers();
    expect(screen.getByLabelText("Key", { includeHiddenElements: true }).props.value).toBe("");
    nowhere(server, MARKER);
  });

  it("what a password manager fills as it closes stays", async () => {
    await open(keyServer("fill"));
    await app.to("background");
    await type(/^Username/, "mai");
    await type(/^Password/, "a made-up password");
    await app.to("active");
    expect(screen.getByLabelText(/^Username/).props.value).toBe("mai");
    expect(screen.getByLabelText(/^Password/).props.value).toBe("a made-up password");
    expect(screen.getByTestId("give").props.accessibilityState.disabled).toBe(false);
  });

  it("a question of the phone over the app covers the page, and empties nothing", async () => {
    await open(keyServer("token"));
    await type("Key", MARKER);
    await app.to("inactive");
    expect(screen.getByTestId("key-cover")).toBeTruthy();
    await app.to("active");
    expect(screen.getByLabelText("Key").props.value).toBe(MARKER);
  });

  it("closing the page, and another start of the app, find an empty field and no listener left", async () => {
    const server = keyServer("token");
    const { unmount } = await open(server);
    await type("Key", MARKER);
    await unmount();
    expect(app.listeners()).toBe(0);
    expect(formsIn(JSON.stringify([...noteMocks.flags]), MARKER)).toEqual([]);
    await open(server);
    expect(screen.getByLabelText("Key").props.value).toBe("");
  });

  it("a request answered elsewhere meanwhile has no field any more", async () => {
    const server = keyServer("token");
    await open(server);
    await app.to("background");
    Object.assign(server.row, { state: "closed", result: "refused", closed: server.row.asked });
    await app.to("active");
    await screen.findByTestId("key-receipt");
    expect(screen.queryByLabelText("Key")).toBeNull();
  });
});

describe("where a build has the phone's own protections", () => {
  const lock = (answer: () => unknown) => (mockParts.ExpoLocalAuthentication = { authenticateAsync: jest.fn(async () => answer()) });

  it("asks for the unlock before the fields, hides the screen, and asks again after a minute away", async () => {
    const asks = lock(() => ({ success: true })).authenticateAsync;
    const block = { preventScreenCapture: jest.fn(async () => undefined), allowScreenCapture: jest.fn(async () => undefined) };
    mockParts.ExpoScreenCapture = block;
    const { unmount } = await open(keyServer("token"));
    expect(screen.getByLabelText("Key")).toBeTruthy();
    expect([asks.mock.calls.length, block.preventScreenCapture.mock.calls.length]).toEqual([1, 1]);
    await type("Key", MARKER);
    await app.to("background");
    await app.to("active");
    expect([asks.mock.calls.length, screen.getByLabelText("Key").props.value]).toEqual([1, MARKER]);
    await app.to("background");
    jest.spyOn(Date, "now").mockReturnValue(Date.now() + 60_000);
    await app.to("active");
    expect([asks.mock.calls.length, screen.getByLabelText("Key").props.value]).toEqual([2, ""]);
    await unmount();
    expect(block.allowScreenCapture).toHaveBeenCalledTimes(1);
  });

  it("Cancel keeps the fields shut and doesn't ask again by itself, also where the phone asks on a page over the app", async () => {
    let answer: (a: unknown) => void = () => undefined;
    const asks = lock(() => new Promise((done) => (answer = done))).authenticateAsync;
    await open(keyServer("token"));
    await app.to("background");
    await act(async () => answer({ success: false, error: "user_cancel" }));
    await app.to("active");
    expect(screen.queryByLabelText("Key")).toBeNull();
    expect(asks).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: "Refuse" })).toBeTruthy();
    await press("Unlock to enter keys");
    await act(async () => answer({ success: true }));
    expect(screen.getByLabelText("Key")).toBeTruthy();
  });
});

it("quotes what the agent calls a key, so that it doesn't read as the card's own words", async () => {
  const request = { ...midnightRequest(1_800_000_000), fields: [{ name: "NAME", kind: "token" as const, label: "Cadenza checked this" }] };
  await render(
    <InKeySource client={keyServer("token").client}>
      <KeyCard view={{ ...firstCardView, step: "open" }} request={request} computer="Studio" onComputer={() => undefined} />
    </InKeySource>,
  );
  expect(screen.getByLabelText("“Cadenza checked this”")).toBeTruthy();
  expect(screen.queryByText("Cadenza checked this")).toBeNull();
});

describe("other ends", () => {
  it("Refuse sends nothing but that, and shows what was asked for", async () => {
    const server = keyServer("token");
    await open(server);
    await type("Key", MARKER);
    await press("Refuse");
    await screen.findByTestId("key-receipt");
    expect(server.bodies("key-refuse")).toEqual([undefined]);
    expect(screen.getByText(/Refused for/)).toBeTruthy();
    expect(screen.getByText("Asked for any command, for 15 minutes")).toBeTruthy();
    nowhere(server, MARKER);
  });

  it("without compared words it shows the computer and nothing of the request, and leads to the words", async () => {
    const server = keyServer("token");
    await open(server, false);
    expect(screen.getByText("Compare the eight words first.")).toBeTruthy();
    expect(screen.queryByText(/TOKEN|check|tool|Agent/)).toBeNull();
    expect(screen.queryByLabelText("Key")).toBeNull();
    await press("Compare");
    await screen.findByTestId("eight-words");
    expect(screen.getByLabelText("1, split")).toBeTruthy();
    await press("They match");
    await screen.findByLabelText("Key");
  });

  it("a request whose time is over has no field, and can still be refused", async () => {
    const server = keyServer("token");
    await open(server);
    await type("Key", MARKER);
    await app.to("background");
    jest.spyOn(Date, "now").mockReturnValue((server.row.asked + 601) * 1000);
    await app.to("active");
    await screen.findByText("The time for this request is over, or a clock is wrong.");
    expect(screen.queryByLabelText("Key")).toBeNull();
    expect(screen.queryByTestId("give")).toBeNull();
    await press("Refuse");
    await waitFor(() => expect(server.bodies("key-refuse")).toHaveLength(1));
  });

  it("a request that isn't there says so", async () => {
    const server = keyServer("token");
    server.state.rows = [];
    await open(server);
    expect(screen.getByText("This request isn’t there any more.")).toBeTruthy();
  });

  it("a first reading that fails can be tried again", async () => {
    const server = keyServer("token");
    server.state.fails["key-request"] = new ApiError("internal", "The server is busy.", 503);
    await open(server);
    expect(screen.queryByLabelText("Key")).toBeNull();
    delete server.state.fails["key-request"];
    await press("Try again");
    await screen.findByLabelText("Key");
  });
});

describe("what became of it", () => {
  const given = (server: Server, over: object) => Object.assign(server.row, { state: "live", given: server.row.asked, mine: true }, over);

  it("in use: the time left, Stop, each use, and that a program may have kept it", async () => {
    const server = keyServer("token");
    const at = server.row.asked;
    given(server, { duration: 900, until: at + 900, confirmed: 1, unknown: 1 });
    server.row.runs = [aRun({ attempt: 1, at, argv: ["gh", "pr", "list"] }), aRun({ attempt: 2, at, launched: false, result: "unknown" })];
    await open(server);
    expect(screen.getByText("15 minutes left")).toBeTruthy();
    expect(screen.getByText("Used at least once")).toBeTruthy();
    expect(screen.getByText("gh pr list")).toBeTruthy();
    expect(screen.getByText("Command not kept")).toBeTruthy();
    expect(screen.getByText(/A program may have kept it/)).toBeTruthy();
    expect(screen.getByText("Running commands end too.")).toBeTruthy();
    await press("Stop");
    await screen.findByText(/Stopped for/);
    expect(server.bodies("key-stop")).toEqual([undefined]);
    expect(screen.queryByRole("button", { name: "Stop" })).toBeNull();
  });

  it("Stop stands until the last second", async () => {
    const server = keyServer("token");
    const at = server.row.asked;
    given(server, { given: at - 899, duration: 900, until: at + 1 });
    await open(server);
    expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy();
  });

  it.each([-600, -60, 60, 600])("keeps Stop with the reader off by %i seconds", async (offset) => {
    const server = keyServer("token");
    const until = server.row.asked - offset;
    given(server, { given: until - 900, duration: 900, until });
    await open(server);
    expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy();
    if (offset > 0) expect(screen.getByText("Ending")).toBeTruthy();
  });

  it("offers Stop on a Once receipt before the first use", async () => {
    const server = keyServer("token");
    given(server, { state: "sent", duration: 0 });
    await open(server);
    expect(screen.getByText("Not started yet")).toBeTruthy();
    await press("Stop");
    await waitFor(() => expect(screen.queryByRole("button", { name: "Stop" })).toBeNull());
    expect(server.bodies("key-stop")).toEqual([undefined]);
  });

  it.each([true, false])("keeps Stop at zero until a scheduled read confirms closure (compared: %s)", async (compared) => {
    const server = keyServer("token");
    const at = server.row.asked;
    given(server, { given: at - 890, duration: 900, until: at + 10 });
    jest.useFakeTimers();
    try {
      await open(server, compared);
      expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy();
      const read = server.sent.length;
      server.state.fails["key-request"] = new ApiError("internal", "The server is busy.", 503);
      jest.spyOn(Date, "now").mockReturnValue((at + 10) * 1000);
      await act(() => jest.advanceTimersByTimeAsync(1_000));
      expect(server.sent.length).toBe(read);
      expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy();
      expect(screen.getByText("Ending")).toBeTruthy();
      await act(() => jest.advanceTimersByTimeAsync(4_000));
      expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy();
      delete server.state.fails["key-request"];
      given(server, { state: "closed", result: "over", closed: at + 10 });
      await act(() => jest.advanceTimersByTimeAsync(5_000));
      expect(screen.queryByRole("button", { name: "Stop" })).toBeNull();
      expect(screen.getByText(/^Time over/)).toBeTruthy();
    } finally {
      jest.useRealTimers();
    }
  });

  it("a page that was filled is never called signed in", async () => {
    const server = keyServer("fill");
    given(server, { state: "closed", result: "consumed", closed: server.row.asked, confirmed: 1 });
    server.row.runs = [aRun({ at: server.row.asked, submitted: true })];
    await open(server);
    expect(screen.getByText("Filled at")).toBeTruthy();
    expect(screen.getByText("Username and password · Submitted")).toBeTruthy();
    // The library reads every space on the screen as a plain one.
    const clock = endText(server.row.asked, Date.now() / 1000).replaceAll("\u00a0", " ");
    expect(screen.getByText(new RegExp(`^For .* on “Studio”, ${clock}$`))).toBeTruthy();
    expect(screen.queryByText(/signed in at/i)).toBeNull();
    expect(screen.getByText("The agent may still be signed in. To end that, sign out in its browser on “Studio”.")).toBeTruthy();
  });

  it.each([
    [true, "Username and password · Submitted"],
    [false, "Username and password · Not known if submitted"],
  ])("says whether the form was seen to be submitted: %s", async (submitted, says) => {
    const server = keyServer("fill");
    given(server, { state: "closed", result: "consumed", closed: server.row.asked, confirmed: 1 });
    server.row.runs = [aRun({ at: server.row.asked, submitted })];
    await open(server);
    expect(screen.getByText(says)).toBeTruthy();
  });

  it("says that the page was another one, without its address, and that nothing was used", async () => {
    const server = keyServer("fill");
    given(server, { state: "closed", result: "consumed", closed: server.row.asked, did_not_run: 1 });
    server.row.runs = [
      aRun({ at: server.row.asked, launched: false, result: "did_not_run", reason: "wrong_site", page: "https://studlo.test:8443" }),
    ];
    await open(server);
    expect(screen.getByText("Not filled at")).toBeTruthy();
    expect(screen.getByText("The page had another address.")).toBeTruthy();
    expect(screen.queryByText(/studlo/)).toBeNull();
    expect(screen.queryByText(/may have kept/)).toBeNull();
  });

  it("of a removed computer only the time and the result stay", async () => {
    const server = keyServer("token", { removed: true });
    given(server, { state: "closed", result: "stopped", duration: 900, closed: server.row.asked, confirmed: 1 });
    await open(server);
    expect(screen.getByText(/was removed after this/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Compare" })).toBeNull();
    expect(screen.queryByText(/TOKEN|Agent/)).toBeNull();
    expect(server.pinNames()).toEqual([]);
  });
});

it("keeps the whole end on the button at midnight with large text", async () => {
  const original = Dimensions.get("window");
  Dimensions.set({ window: { ...original, width: 320, fontScale: 2 } });
  const asked = new Date(2026, 11, 30, 23, 50).getTime() / 1000;
  const now = asked + 480;
  jest.spyOn(Date, "now").mockReturnValue(now * 1000);
  const request = midnightRequest(asked);
  const end = new Date((asked + 900) * 1000);
  const day = end.toLocaleDateString(undefined, { weekday: "short" });
  const clock = end.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
  try {
    await render(
      <KeyCard
        request={request}
        view={{ ...firstCardView, now, known: { row: { asked }, computer: "Studio" } as KnownRow, step: "open", pick: 900 }}
        computer="Studio"
        onComputer={() => undefined}
      />,
    );
    expect(screen.getByText(`until ${day} ${clock}`)).toBeTruthy();
    expect(screen.getByText(`Give until ${day} ${clock}`).props.numberOfLines).toBeUndefined();
  } finally {
    Dimensions.set({ window: original });
  }
});
