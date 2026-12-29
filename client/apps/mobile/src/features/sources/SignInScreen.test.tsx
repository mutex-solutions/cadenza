import { afterAll, afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import type { ReactElement } from "react";
import { act, fireEvent, render as renderBare, screen, waitFor, within } from "@testing-library/react-native";
import { AppState, BackHandler, ScrollView, TextInput } from "react-native";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { signInInBrowser } from "../../native/browserSignIn";
import { useDiscovery } from "../../native/discovery";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { connectionLine } from "@cadenza/app-state";
import { fakeKeyboard } from "../../test/keyboard";
import { SafeArea } from "../../test/safeArea";
import { fakeClient } from "../../test/source";
import { SignInScreen } from "./SignInScreen";
import { screenReaderProblems } from "../../test/a11y";

const render = (ui: ReactElement) => renderBare(ui, { wrapper: SafeArea });

const mockFake = { current: fakeClient({}), baseUrls: [] as string[] };
jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<object>("@cadenza/app-transport"),
  createClient: (o: { baseUrl: string }) => {
    mockFake.baseUrls.push(o.baseUrl);
    return mockFake.current.client;
  },
}));
jest.mock("../../native/browserSignIn", () => ({ signInInBrowser: jest.fn() }));
jest.mock("../../native/deviceName", () => ({ deviceName: () => "Pixel 9 (Cadenza app)" }));
jest.mock("../../native/appKey", () => ({ newAppKey: () => "k".repeat(64) }));
jest.mock("../../native/installId", () => ({ installIdFor: async () => "this-install" }));
jest.mock("../../native/discovery", () => ({ useDiscovery: jest.fn(() => ({ servers: [], failed: false })) }));

const browser = jest.mocked(signInInBrowser);
const discovery = jest.mocked(useDiscovery);
const APP_TOKEN = { kind: "app" as const, access: "a", refresh: "r", expiresAt: 0 };
const EMPTY_DISCOVERY = { servers: [], failed: false };
const PUBLIC = { version: { mode: "public" }, "signin-methods": { passkey: true, email_link: true, email_code: true, password: false } };
const PUBLIC_PASSWORD = {
  version: { mode: "public", setup_needed: false },
  "signin-methods": { passkey: false, email_link: false, password: true },
};
const PENDING_LOCAL = {
  version: { mode: "local" },
  "signin-methods": { passkey: false, email_link: false, password: false },
  "trusted-device-request": { request_id: "r1", code: "KQ7-4XM", secret: "s", expires: Date.now() + 600_000 },
  "trusted-device-poll": { status: "pending" },
};
const HOME: DiscoveredServer = { serverId: "home", name: "Home server", mode: "local", url: "http://192.168.1.5:7380", version: "0.2.4" };
const WORK: DiscoveredServer = { serverId: "work", name: "Work", mode: "public", url: "https://work.local", version: "0.2.4" };

const NOTHING = { sync: false, publish: false };

const noop = async () => undefined;

async function connectWith(address: string) {
  await fireEvent.changeText(screen.getByLabelText("Type the address"), address);
  await fireEvent.press(screen.getByTestId("connect-continue"));
}

const originalAppState = AppState.currentState;

afterAll(() => {
  Object.defineProperty(AppState, "currentState", { value: originalAppState, configurable: true });
});

afterEach(() => {
  jest.useRealTimers();
});

beforeEach(() => {
  Object.defineProperty(AppState, "currentState", { value: "active", configurable: true });
  browser.mockReset();
  mockFake.current = fakeClient({});
  mockFake.baseUrls = [];
  discovery.mockReset();
  discovery.mockReturnValue(EMPTY_DISCOVERY);
});

describe("SignInScreen: Welcome", () => {
  it("offers two ways in and a quiet Not now, and never looks on the network", async () => {
    const onLater = jest.fn();
    await render(<SignInScreen welcome onDone={noop} onLater={onLater} />);
    expect(screen.getByRole("header", { name: "Welcome to Cadenza" })).toBeTruthy();
    expect(screen.getByText("Read what your agents make, and answer when they ask.")).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Connect your server, Find it on this network/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Sign in to Cadenza Hosted, Run by us at cadenza\.mutex\.solutions/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Not now" })).toBeTruthy();
    expect(discovery).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Not now" }));
    expect(onLater).toHaveBeenCalled();
    expect(mockFake.baseUrls).toEqual([]);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("signs in to the hosted server in the browser, and Back returns to the Welcome", async () => {
    mockFake.current = fakeClient(PUBLIC);
    await render(<SignInScreen welcome onDone={noop} />);
    await fireEvent.press(screen.getByTestId("welcome-hosted"));
    expect(await screen.findByRole("header", { name: "Sign in to cadenza.mutex.solutions" })).toBeTruthy();
    expect(mockFake.baseUrls).toEqual(["https://cadenza.mutex.solutions"]);
    expect(discovery).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(screen.getByRole("header", { name: "Welcome to Cadenza" })).toBeTruthy();
  });

  it("goes one step back with Android's Back, and leaves the app only from the Welcome", async () => {
    const listeners: (() => unknown)[] = [];
    const listen = jest.spyOn(BackHandler, "addEventListener").mockImplementation((_, handler) => {
      const ask = () => handler({} as never);
      listeners.push(ask);
      return { remove: () => void listeners.splice(listeners.indexOf(ask), 1) };
    });
    // As on the phone: the newest listener first.
    const back = () => act(async () => void (handled = [...listeners].reverse().some((ask) => ask())));
    let handled = false;
    mockFake.current = fakeClient(PUBLIC);
    await render(<SignInScreen welcome onDone={noop} />);
    await back();
    expect(handled).toBe(false);
    await fireEvent.press(screen.getByTestId("welcome-connect"));
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByRole("button", { name: "Sign in with an email code" }));
    await back();
    expect(screen.getByRole("header", { name: "Sign in to cadenza.example.com" })).toBeTruthy();
    await back();
    expect(screen.getByRole("header", { name: "Connect your server" })).toBeTruthy();
    await back();
    expect(handled).toBe(true);
    expect(screen.getByRole("header", { name: "Welcome to Cadenza" })).toBeTruthy();
    await back();
    expect(handled).toBe(false);
    listen.mockRestore();
  });

  it("doesn't offer Cadenza Hosted when a source's server has it turned off, and says why", async () => {
    await render(<SignInScreen welcome hostedOffBy="Work" onDone={noop} />);
    expect(screen.queryByTestId("welcome-hosted")).toBeNull();
    expect(screen.getByText("Work has Cadenza Hosted turned off, so it isn't offered here.")).toBeTruthy();
    expect(screen.getByTestId("welcome-connect")).toBeTruthy();
  });

  it("says when the hosted server can't be reached, on the Welcome", async () => {
    mockFake.current = fakeClient({ version: new Error("Network request failed") });
    await render(<SignInScreen welcome onDone={noop} />);
    await fireEvent.press(screen.getByTestId("welcome-hosted"));
    expect(await screen.findByText("Couldn't reach this server. Check the address and try again.")).toBeTruthy();
    expect(screen.getByRole("header", { name: "Welcome to Cadenza" })).toBeTruthy();
  });
});

describe("SignInScreen: the phone fails", () => {
  it("says so in plain words when the phone can't keep the sign-in, not in the system's", async () => {
    const log = jest.spyOn(console, "warn").mockImplementation(() => undefined);
    const raw = new Error("Calling the 'getValueWithKeyAsync' function has failed\n→ Caused by: A required entitlement is not present.");
    mockFake.current = fakeClient(PUBLIC);
    browser.mockResolvedValue(APP_TOKEN);
    await render(<SignInScreen welcome onDone={() => Promise.reject(raw)} />);
    await fireEvent.press(screen.getByTestId("welcome-hosted"));
    await fireEvent.press(await screen.findByTestId("signin-browser"));
    expect(await screen.findByText("Couldn't sign in. Try again.")).toBeTruthy();
    expect(screen.queryByText(/getValueWithKeyAsync|entitlement/)).toBeNull();
    expect(log).toHaveBeenCalledWith(expect.any(String), raw);
    log.mockRestore();
  });
});

describe("SignInScreen: Connect your server", () => {
  it("starts looking on the network only here, after saying why", async () => {
    await render(<SignInScreen welcome onDone={noop} />);
    expect(discovery).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByTestId("welcome-connect"));
    expect(screen.getByRole("header", { name: "Connect your server" })).toBeTruthy();
    expect(screen.getByText("Cadenza looks for servers on your Wi-Fi. Your phone may ask for permission.")).toBeTruthy();
    expect(discovery).toHaveBeenLastCalledWith(true);
    expect(screen.getByPlaceholderText("192.168.1.20:24817")).toBeTruthy();
    expect(screen.getByText("Looking for servers on your network…")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(screen.getByRole("header", { name: "Welcome to Cadenza" })).toBeTruthy();
    expect(discovery).toHaveBeenCalledTimes(1);
  });

  it("keeps the chosen server visible while checking it with discovery paused", async () => {
    discovery.mockImplementation((active) => ({ servers: active ? [HOME, WORK] : [], failed: false }));
    mockFake.current = fakeClient({ version: () => new Promise(() => undefined) });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await fireEvent.press(screen.getByTestId("discovered-home"));
    expect(discovery).toHaveBeenLastCalledWith(false);
    expect(screen.queryByText(/No server found/)).toBeNull();
    expect(screen.getByTestId("discovered-home").props.accessibilityState.busy).toBe(true);
    expect(screen.getByTestId("discovered-work")).toBeDisabled();
  });

  it("lists servers found on the network, and a tap connects to one", async () => {
    discovery.mockImplementation((active: boolean) => ({ servers: active ? [HOME, WORK] : [], failed: false }));
    mockFake.current = fakeClient(PENDING_LOCAL);
    jest.useFakeTimers();
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    expect(screen.getByRole("header", { name: "Found on this network" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Home server, Local, http://192.168.1.5:7380" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Work, Public, https://work.local" })).toBeTruthy();
    expect(screen.getByLabelText("Or type the address")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("discovered-home"));
    expect(await screen.findByRole("header", { name: "Approve this phone" })).toBeTruthy();
    expect(mockFake.baseUrls[0]).toBe("http://192.168.1.5:7380");
  });

  it("keeps the address and Continue above the keyboard with four servers found, the address alone where both don't fit", async () => {
    const servers = ["a", "b", "c", "d"].map((serverId) => ({ ...HOME, serverId, url: `http://192.168.1.5:738${serverId}` }));
    discovery.mockReturnValue({ servers, failed: false });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    const form = screen.getByTestId("step-form");
    expect(within(form).getByTestId("server-url")).toBeTruthy();
    expect(within(form).getByTestId("connect-continue")).toBeTruthy();
    const step = screen.getByTestId("step");
    const scrollTo = jest
      .spyOn(ScrollView.prototype as unknown as { scrollTo: (o: object) => void }, "scrollTo")
      .mockImplementation(() => undefined);
    const layout = (height: number) => ({ nativeEvent: { layout: { x: 0, y: 0, width: 390, height } } });
    await fireEvent(form, "layout", layout(140));
    await fireEvent(step, "contentSizeChange", 390, 600);
    await fireEvent(step, "layout", layout(700));
    expect(scrollTo).not.toHaveBeenCalled();
    const focused = jest.spyOn(TextInput.State, "currentlyFocusedInput").mockReturnValue({} as never);
    await fireEvent(step, "layout", layout(380));
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 220, animated: true });
    await fireEvent(step, "layout", layout(100));
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 600 - 32 - 140, animated: true });
    focused.mockRestore();
    scrollTo.mockRestore();
  });

  it("goes to Continue on an iPhone once the keyboard is up, as iOS drops a scroll while its list still gets shorter", async () => {
    const keyboard = fakeKeyboard();
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    const step = screen.getByTestId("step");
    const scrollTo = jest
      .spyOn(ScrollView.prototype as unknown as { scrollTo: (o: object) => void }, "scrollTo")
      .mockImplementation(() => undefined);
    const focused = jest.spyOn(TextInput.State, "currentlyFocusedInput").mockReturnValue({} as never);
    const layout = (height: number) => ({ nativeEvent: { layout: { x: 0, y: 0, width: 390, height } } });
    await fireEvent(screen.getByTestId("step-form"), "layout", layout(137));
    await fireEvent(step, "contentSizeChange", 390, 601);
    await fireEvent(step, "layout", layout(448));
    scrollTo.mockClear();
    await keyboard.show(336);
    expect(scrollTo).toHaveBeenCalledWith({ y: 153, animated: true });
    focused.mockRestore();
    scrollTo.mockRestore();
    keyboard.restore();
  });

  it("adds the scheme to a bare address: https for a name, http for a LAN address", async () => {
    mockFake.current = fakeClient(PUBLIC);
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    expect(await screen.findByRole("header", { name: "Sign in to cadenza.example.com" })).toBeTruthy();
    expect(mockFake.baseUrls[0]).toBe("https://cadenza.example.com");

    mockFake.baseUrls = [];
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("192.168.1.20:8080");
    expect(await screen.findByRole("header", { name: "Sign in to 192.168.1.20:8080" })).toBeTruthy();
    expect(mockFake.baseUrls[0]).toBe("http://192.168.1.20:8080");
    expect(screen.getByText(/isn't encrypted/)).toBeTruthy();
  });

  it("shows what's wrong with the address under the field, before calling anything", async () => {
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("http://cadenza.example.com");
    expect(screen.getByText(/Use https:\/\/ for servers on the internet/)).toBeTruthy();
    expect(screen.getByRole("header", { name: "Connect your server" })).toBeTruthy();
    expect(mockFake.baseUrls).toEqual([]);
    await connectWith("");
    expect(screen.getByText("Enter your Cadenza server address.")).toBeTruthy();
  });

  it("pauses discovery while the app is in the background and resumes when active", async () => {
    let onChange: ((state: string) => void) | null = null;
    const remove = jest.fn();
    const spy = jest.spyOn(AppState, "addEventListener").mockImplementation((_type, handler) => {
      onChange = handler as unknown as (state: string) => void;
      return { remove } as unknown as ReturnType<typeof AppState.addEventListener>;
    });
    try {
      await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
      expect(discovery).toHaveBeenLastCalledWith(true);
      await act(async () => onChange?.("background"));
      expect(discovery).toHaveBeenLastCalledWith(false);
      await act(async () => onChange?.("active"));
      expect(discovery).toHaveBeenLastCalledWith(true);
    } finally {
      spy.mockRestore();
    }
  });

  it("stops promising a scan when discovery reports a failure", async () => {
    discovery.mockReturnValue({ servers: [], failed: true });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    expect(screen.queryByText("Looking for servers on your network…")).toBeNull();
    expect(screen.getByText(/same Wi-Fi.*Settings → Devices → Approve device/)).toBeTruthy();
  });

  it("checks a known source's address straight away, without looking on the network", async () => {
    mockFake.current = fakeClient(PUBLIC);
    await render(<SignInScreen start={{ url: "https://cz.example", trusted: true }} onDone={noop} onCancel={() => undefined} />);
    expect(await screen.findByRole("header", { name: "Sign in to cz.example" })).toBeTruthy();
    expect(discovery).not.toHaveBeenCalledWith(true);
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(screen.getByLabelText("Type the address").props.value).toBe("https://cz.example");
    expect(discovery).not.toHaveBeenCalledWith(true);
  });

  it("waits for Continue on an address a link named, and says which server it is", async () => {
    mockFake.current = fakeClient(PENDING_LOCAL);
    jest.useFakeTimers();
    await render(<SignInScreen start={{ url: "http://192.168.1.9:7380", trusted: false }} onDone={noop} onCancel={() => undefined} />);
    expect(screen.getByText(/A link asked to open 192\.168\.1\.9:7380\. Check it's a server you trust/)).toBeTruthy();
    expect(screen.getByLabelText("Type the address").props.value).toBe("http://192.168.1.9:7380");
    await act(async () => {
      jest.advanceTimersByTime(5000);
    });
    expect(mockFake.baseUrls).toEqual([]);
    expect(mockFake.current.call).not.toHaveBeenCalled();
    expect(discovery).not.toHaveBeenCalledWith(true);
    await fireEvent.press(screen.getByTestId("connect-continue"));
    expect(await screen.findByRole("header", { name: "Approve this phone" })).toBeTruthy();
  });

  it("checks once when Continue is pressed twice or Return follows a tap", async () => {
    let answer: (v: unknown) => void = () => undefined;
    mockFake.current = fakeClient({ ...PUBLIC, version: () => new Promise((r) => (answer = r)) });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await fireEvent.changeText(screen.getByLabelText("Type the address"), "cadenza.example.com");
    await fireEvent.press(screen.getByTestId("connect-continue"));
    await fireEvent(screen.getByLabelText("Type the address"), "submitEditing");
    await fireEvent.press(screen.getByTestId("connect-continue"));
    await act(async () => answer({ mode: "public" }));
    expect(await screen.findByTestId("signin-browser")).toBeTruthy();
    expect(mockFake.current.call.mock.calls.filter(([n]) => n === "version")).toHaveLength(1);
    // It's a 6-digit code, not a link, and the idle button doesn't read busy.
    expect(screen.getByText(/emails you a 6-digit code/)).toBeTruthy();
    expect(screen.queryByText(/email link/)).toBeNull();
    expect(screen.getByTestId("signin-browser").props.accessibilityState).toEqual({ disabled: false, busy: false });
  });
});

describe("SignInScreen: the next step", () => {
  it("on a Local server shows Approve this phone, then hands over the source once approved", async () => {
    mockFake.current = fakeClient({ ...PENDING_LOCAL, "trusted-device-poll": { status: "approved", token: "tok", device_id: "d9" } });
    const onDone = jest.fn(async (_u: string, _t: unknown, _also: unknown) => undefined);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("http://192.168.1.5:8080");
    await waitFor(() =>
      expect(onDone).toHaveBeenCalledWith("http://192.168.1.5:8080", { kind: "password", token: "tok", deviceId: "d9" }, NOTHING),
    );
    expect(browser).not.toHaveBeenCalled();
    expect(mockFake.current.call).toHaveBeenCalledWith("trusted-device-request", {
      body: { name: "Pixel 9 (Cadenza app)", install_id: "this-install", kind: "phone" },
    });
  });

  it("Approve this phone says where to approve, shows the code large, and Cancel goes back", async () => {
    jest.useFakeTimers();
    mockFake.current = fakeClient(PENDING_LOCAL);
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("http://192.168.1.5:8080");
    expect(await screen.findByRole("header", { name: "Approve this phone" })).toBeTruthy();
    expect(screen.getByText(/open Cadenza → Settings → Devices and approve Pixel 9 \(Cadenza app\)/)).toBeTruthy();
    expect(await screen.findByLabelText("Code K Q 7, 4 X M")).toBeTruthy();
    expect(screen.getByText("Waiting for approval…")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Use a password instead" })).toBeNull();
    await fireEvent.press(screen.getByTestId("device-cancel"));
    expect(screen.getByRole("header", { name: "Connect your server" })).toBeTruthy();
  });

  it("on a Public server signs in with a code from a signed-in device, and Back returns to the ways in", async () => {
    mockFake.current = fakeClient({
      ...PUBLIC,
      "trusted-device-request": { request_id: "r1", code: "KQ7-4XM", secret: "s", expires: Date.now() + 600_000 },
      "trusted-device-poll": { status: "pending" },
      "trusted-device-cancel": undefined,
    });
    const onDone = jest.fn(async (_u: string, _t: unknown, _also: unknown) => undefined);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByTestId("use-device-code"));
    expect(await screen.findByRole("header", { name: "Sign in with a code" })).toBeTruthy();
    expect(await screen.findByLabelText("Code K Q 7, 4 X M")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("device-cancel"));
    expect(await screen.findByTestId("signin-browser")).toBeTruthy();
    await waitFor(() =>
      expect(mockFake.current.call).toHaveBeenCalledWith("trusted-device-cancel", { params: { id: "r1" }, body: { secret: "s" } }),
    );

    mockFake.current = fakeClient({
      ...PUBLIC,
      "trusted-device-request": { request_id: "r2", code: "AAA-111", secret: "s2", expires: Date.now() + 600_000 },
      "trusted-device-poll": { status: "approved", token: "acc", device_id: "d9", refresh_token: "ref", expires: 99 },
    });
    await fireEvent.press(screen.getByTestId("use-device-code"));
    await waitFor(() =>
      expect(onDone).toHaveBeenCalledWith(
        "https://cadenza.example.com",
        { kind: "app", access: "acc", refresh: "ref", expiresAt: 99 },
        NOTHING,
      ),
    );
    expect(browser).not.toHaveBeenCalled();
  });

  it("on a Public server continues in the browser and hands over the source", async () => {
    mockFake.current = fakeClient(PUBLIC);
    browser.mockResolvedValue(APP_TOKEN);
    const onDone = jest.fn(async (_u: string, _t: unknown, _also: unknown) => undefined);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com/");
    expect(await screen.findByText(/cadenza\.example\.com emails you a 6-digit code/)).toBeTruthy();
    expect(browser).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByTestId("signin-browser"));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("https://cadenza.example.com", APP_TOKEN, NOTHING));
    expect(browser).toHaveBeenCalledWith("https://cadenza.example.com");
  });

  it("stays put when the browser is closed", async () => {
    mockFake.current = fakeClient(PUBLIC);
    browser.mockResolvedValue(null);
    const onDone = jest.fn(noop);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByTestId("signin-browser"));
    await waitFor(() => expect(browser).toHaveBeenCalled());
    expect(onDone).not.toHaveBeenCalled();
    expect(screen.getByTestId("signin-browser")).toBeEnabled();
  });

  it("offers a password only when the server takes one", async () => {
    mockFake.current = fakeClient(PUBLIC);
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await screen.findByTestId("signin-browser");
    expect(screen.queryByRole("button", { name: "Use a password instead" })).toBeNull();

    mockFake.current = fakeClient(PUBLIC_PASSWORD);
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    expect(await screen.findByRole("button", { name: "Use a password instead" })).toBeTruthy();
  });

  it("offers a password on a Local server that takes one", async () => {
    jest.useFakeTimers();
    mockFake.current = fakeClient({ ...PENDING_LOCAL, "signin-methods": { passkey: false, email_link: false, password: true } });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("http://192.168.1.5:8080");
    await fireEvent.press(await screen.findByRole("button", { name: "Use a password instead" }));
    expect(screen.getByRole("header", { name: "Sign in with a password" })).toBeTruthy();
  });

  it("signs in with a password, and shows a wrong one and a server with none yet", async () => {
    mockFake.current = fakeClient({ ...PUBLIC_PASSWORD, login: { token: "sess" } });
    const onDone = jest.fn(async (_u: string, _t: unknown, _also: unknown) => undefined);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByRole("button", { name: "Use a password instead" }));
    expect(screen.getByText("cadenza.example.com still uses its owner password.")).toBeTruthy();
    expect(screen.getByTestId("login")).toBeDisabled();
    await fireEvent.changeText(screen.getByLabelText("Password"), "hunter2");

    mockFake.current = fakeClient({ ...PUBLIC_PASSWORD, login: new PlainError("Wrong password") });
    await fireEvent.press(screen.getByTestId("login"));
    expect(await screen.findByText("Wrong password.")).toBeTruthy();

    mockFake.current = fakeClient({ ...PUBLIC_PASSWORD, version: { mode: "public", setup_needed: true } });
    await fireEvent.press(screen.getByTestId("login"));
    expect(await screen.findByText(/This server has no password yet\. Open https:\/\/cadenza\.example\.com/)).toBeTruthy();

    mockFake.current = fakeClient({ ...PUBLIC_PASSWORD, login: { token: "sess" } });
    await fireEvent.press(screen.getByTestId("login"));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("https://cadenza.example.com", { kind: "password", token: "sess" }, NOTHING));
    expect(mockFake.current.call).toHaveBeenCalledWith("login", { body: { password: "hunter2", device_name: "Pixel 9 (Cadenza app)" } });
    expect(browser).not.toHaveBeenCalled();
  });

  it("takes a password on a server too old to list its sign-in methods (404)", async () => {
    mockFake.current = fakeClient({ version: { mode: "public" }, "signin-methods": new ApiError("not_found", "Not found", 404) });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    expect(await screen.findByRole("button", { name: "Use a password instead" })).toBeTruthy();
  });

  it.each([
    ["a 503", new ApiError("unavailable", "Down for a moment", 503)],
    ["a timeout", new ApiError("network", "Timed out", 0)],
    ["a malformed answer", { password: "yes" }],
    ["an SSO-only server", { passkey: false, email_link: false, password: false, sso: { name: "Okta" }, sso_only: true }],
  ])("leaves the password out on %s", async (_name, methods) => {
    mockFake.current = fakeClient({ version: { mode: "public" }, "signin-methods": methods });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await screen.findByTestId("signin-browser");
    expect(screen.queryByRole("button", { name: "Use a password instead" })).toBeNull();
  });

  it("sends a password that also needs the passkey to the browser, without saving a source", async () => {
    mockFake.current = fakeClient({ ...PUBLIC_PASSWORD, login: { second_factor: "passkey" } });
    const onDone = jest.fn(noop);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByRole("button", { name: "Use a password instead" }));
    await fireEvent.changeText(screen.getByLabelText("Password"), "hunter2");
    await fireEvent.press(screen.getByTestId("login"));
    expect(await screen.findByText(/also needs its passkey/)).toBeTruthy();
    expect(screen.getByTestId("signin-browser")).toBeTruthy();
    expect(onDone).not.toHaveBeenCalled();
  });

  it("refuses a password answer with no token", async () => {
    mockFake.current = fakeClient({ ...PUBLIC_PASSWORD, login: {} });
    const onDone = jest.fn(noop);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByRole("button", { name: "Use a password instead" }));
    await fireEvent.changeText(screen.getByLabelText("Password"), "hunter2");
    await fireEvent.press(screen.getByTestId("login"));
    expect(await screen.findByText(/didn't sign you in/)).toBeTruthy();
    expect(onDone).not.toHaveBeenCalled();
  });
});

describe("SignInScreen: answers that come too late", () => {
  it("Back during a slow check doesn't reopen the next step", async () => {
    let answer: (v: unknown) => void = () => undefined;
    mockFake.current = fakeClient({ ...PENDING_LOCAL, version: () => new Promise((r) => (answer = r)) });
    await render(<SignInScreen welcome onDone={noop} />);
    await fireEvent.press(screen.getByTestId("welcome-connect"));
    await connectWith("http://192.168.1.5:8080");
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    await act(async () => answer({ mode: "local" }));
    expect(screen.getByRole("header", { name: "Welcome to Cadenza" })).toBeTruthy();
    expect(screen.queryByText("Approve this phone")).toBeNull();
    expect(mockFake.current.call).not.toHaveBeenCalledWith("trusted-device-request", expect.anything());
  });

  it("a password answer after Back saves nothing", async () => {
    let answer: (v: unknown) => void = () => undefined;
    mockFake.current = fakeClient({ ...PUBLIC_PASSWORD, login: () => new Promise((r) => (answer = r)) });
    const onDone = jest.fn(noop);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByRole("button", { name: "Use a password instead" }));
    await fireEvent.changeText(screen.getByLabelText("Password"), "hunter2");
    await fireEvent.press(screen.getByTestId("login"));
    await waitFor(() => expect(mockFake.current.call).toHaveBeenCalledWith("login", expect.anything()));
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    await act(async () => answer({ token: "sess" }));
    expect(onDone).not.toHaveBeenCalled();
    expect(screen.getByTestId("signin-browser")).toBeTruthy();
  });

  it("a browser sign-in that returns after Back saves nothing", async () => {
    let answer: (v: typeof APP_TOKEN) => void = () => undefined;
    mockFake.current = fakeClient(PUBLIC);
    browser.mockImplementation(() => new Promise((r) => (answer = r)));
    const onDone = jest.fn(noop);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByTestId("signin-browser"));
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    await act(async () => answer(APP_TOKEN));
    expect(onDone).not.toHaveBeenCalled();
    expect(screen.getByRole("header", { name: "Connect your server" })).toBeTruthy();
  });

  it("an approval that answers after switching to the password saves nothing", async () => {
    let answer: (v: unknown) => void = () => undefined;
    mockFake.current = fakeClient({
      ...PENDING_LOCAL,
      "signin-methods": { passkey: false, email_link: false, password: true },
      "trusted-device-poll": () => new Promise((r) => (answer = r)),
    });
    const onDone = jest.fn(noop);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("http://192.168.1.5:8080");
    await screen.findByLabelText("Code K Q 7, 4 X M");
    await waitFor(() => expect(mockFake.current.call).toHaveBeenCalledWith("trusted-device-poll", expect.anything()));
    await fireEvent.press(screen.getByRole("button", { name: "Use a password instead" }));
    await act(async () => answer({ status: "approved", token: "late", device_id: "d1" }));
    expect(onDone).not.toHaveBeenCalled();
    expect(screen.getByRole("header", { name: "Sign in with a password" })).toBeTruthy();
  });

  it("an approved phone that can't be saved says so and offers Try again", async () => {
    mockFake.current = fakeClient({ ...PENDING_LOCAL, "trusted-device-poll": { status: "approved", token: "tok", device_id: "d9" } });
    const onDone = jest
      .fn(async (_u: string, _t: unknown) => undefined)
      .mockRejectedValueOnce(new PlainError("That server is already a source under another name"));
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("http://192.168.1.5:8080");
    expect(await screen.findByText("That server is already a source under another name.")).toBeTruthy();
    expect(screen.queryByText("Waiting for approval…")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(2));
  });
});

describe("SignInScreen: an emailed code", () => {
  const SENT = { attempt: "att1", expires: Date.now() + 600_000, resend_in: 30 };
  const TOKENS = { access_token: "acc", refresh_token: "ref", expires: 123 };

  async function toCode(answers: Record<string, unknown>) {
    mockFake.current = fakeClient({ ...PUBLIC, "email-link": SENT, ...answers });
    const onDone = jest.fn(async (_u: string, _t: unknown, _also: unknown) => undefined);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByRole("button", { name: "Sign in with an email code" }));
    expect(screen.getByRole("header", { name: "Sign in with an email code" })).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Email"), "nope");
    await fireEvent.press(screen.getByTestId("send-code"));
    expect(await screen.findByText("Enter an email like you@acme.dev")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Email"), "you@acme.dev");
    await fireEvent.press(screen.getByTestId("send-code"));
    expect(await screen.findByText("Enter the code we sent to you@acme.dev.")).toBeTruthy();
    return onDone;
  }

  it("signs in in the app with the code, without the browser", async () => {
    const onDone = await toCode({ "app-token": TOKENS });
    expect(mockFake.current.call).toHaveBeenCalledWith("email-link", { body: { email: "you@acme.dev", app_key: "k".repeat(64) } });
    expect(screen.getByTestId("code-signin")).toBeDisabled();
    await fireEvent.changeText(screen.getByLabelText("Code"), "123 456");
    expect(screen.getByLabelText("Code").props.value).toBe("123456");
    expect(screen.getByLabelText("Code").props.textContentType).toBe("oneTimeCode");
    await fireEvent.press(screen.getByTestId("code-signin"));
    await waitFor(() =>
      expect(onDone).toHaveBeenCalledWith(
        "https://cadenza.example.com",
        { kind: "app", access: "acc", refresh: "ref", expiresAt: 123 },
        NOTHING,
      ),
    );
    expect(mockFake.current.call).toHaveBeenCalledWith("app-token", {
      body: { grant: "email_code", attempt: "att1", code: "123456", device_name: "Pixel 9 (Cadenza app)", app_key: "k".repeat(64) },
    });
    expect(browser).not.toHaveBeenCalled();
  });

  it.each([0, -86_400_000])("shows a wrong code, Resend after its countdown (clock set %d ms), and another address", async (jump) => {
    jest.useFakeTimers();
    let n = 0;
    const onDone = await toCode({ "app-token": new PlainError("wrong code"), "email-link": () => ({ ...SENT, attempt: `att${++n}` }) });
    await fireEvent.changeText(screen.getByLabelText("Code"), "000000");
    await fireEvent.press(screen.getByTestId("code-signin"));
    expect(await screen.findByText("Wrong code.")).toBeTruthy();
    expect(onDone).not.toHaveBeenCalled();
    // A countdown that is announced talks every second.
    expect(screen.getByText("Resend in 30s").props.accessibilityLiveRegion).toBeUndefined();
    expect(screen.queryByTestId("resend-code")).toBeNull();
    jest.setSystemTime(Date.now() + jump);
    await act(async () => {
      jest.advanceTimersByTime(30_000);
    });
    await fireEvent.press(screen.getByTestId("resend-code"));
    await waitFor(() => expect(mockFake.current.call.mock.calls.filter((c) => c[0] === "email-link")).toHaveLength(2));
    expect(await screen.findByText("Resend in 30s")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("other-email"));
    expect(screen.getByLabelText("Email")).toBeTruthy();
  });

  it("leads with the emailed code, the browser second, on a server that emails codes", async () => {
    mockFake.current = fakeClient(PUBLIC);
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    const email = await screen.findByRole("button", { name: "Sign in with an email code" });
    const browser = screen.getByRole("button", { name: "Continue in the browser" });
    const order = screen.getAllByRole("button").map((b) => b.props.accessibilityLabel ?? "");
    expect(order.indexOf(email.props.accessibilityLabel)).toBeLessThan(order.indexOf(browser.props.accessibilityLabel));
    expect(screen.queryByText(/company's sign-in/)).toBeNull();
  });

  it("is offered only by a server that says it emails codes, not one with links only", async () => {
    mockFake.current = fakeClient({ ...PUBLIC, "signin-methods": { passkey: true, email_link: true, password: true } });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await screen.findByRole("button", { name: "Use a password instead" });
    expect(screen.queryByRole("button", { name: "Sign in with an email code" })).toBeNull();
  });

  it("falls back to the browser when the server answers with no attempt", async () => {
    mockFake.current = fakeClient({ ...PUBLIC, "email-link": {} });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByRole("button", { name: "Sign in with an email code" }));
    await fireEvent.changeText(screen.getByLabelText("Email"), "you@acme.dev");
    await fireEvent.press(screen.getByTestId("send-code"));
    expect(await screen.findByText("This server can't send a code to the app. Continue to sign in in the browser.")).toBeTruthy();
    expect(screen.getByTestId("signin-browser")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Sign in with an email code" })).toBeNull();
  });
});

describe("SignInScreen: open sign-up", () => {
  const OPEN = {
    ...PUBLIC,
    version: { mode: "public", signup: "open", legal: { terms_version: "2026-12", terms_url: "https://cadenza.example.com/terms" } },
    "email-link": { attempt: "att1", expires: Date.now() + 600_000, resend_in: 30 },
  };

  it("says Sign in or create an account, and accepts the terms with the emailed code", async () => {
    mockFake.current = fakeClient(OPEN);
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    expect(await screen.findByRole("header", { name: "Sign in or create an account" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Sign in with an email code" }));
    expect(screen.getByRole("header", { name: "Sign in or create an account" })).toBeTruthy();
    expect(screen.getByTestId("terms-line")).toHaveTextContent("By continuing you accept the Terms.");
    await fireEvent.changeText(screen.getByLabelText("Email"), "new@acme.dev");
    await fireEvent.press(screen.getByTestId("send-code"));
    await waitFor(() =>
      expect(mockFake.current.call).toHaveBeenCalledWith("email-link", {
        body: { email: "new@acme.dev", app_key: "k".repeat(64), accept_terms: "2026-12" },
      }),
    );
  });

  it("keeps today's wording and sends no terms when sign-up is invite-only", async () => {
    mockFake.current = fakeClient({ ...OPEN, version: { mode: "public", signup: "invite", legal: { terms_version: "2026-12" } } });
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    expect(await screen.findByRole("header", { name: "Sign in to cadenza.example.com" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Sign in with an email code" }));
    expect(screen.getByRole("header", { name: "Sign in with an email code" })).toBeTruthy();
    expect(screen.queryByTestId("terms-line")).toBeNull();
  });
});

describe("SignInScreen: what else to use the source for", () => {
  it("offers settings sync and publishing on a Public source, off until chosen, and hands the choice over", async () => {
    mockFake.current = fakeClient(PUBLIC);
    browser.mockResolvedValue(APP_TOKEN);
    const onDone = jest.fn(async (_u: string, _t: unknown, _also: unknown) => undefined);
    await render(<SignInScreen publishers={["Home"]} onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    expect(await screen.findByRole("header", { name: "Also use it for" })).toBeTruthy();
    expect(screen.getByText(/Keep this phone's settings on cadenza\.example\.com.*Sign-ins never sync\./)).toBeTruthy();
    expect(screen.getByText(connectionLine("Home"))).toBeTruthy();
    expect(screen.getByRole("switch", { name: /^Settings sync/ }).props.accessibilityState.checked).toBe(false);
    expect(screen.getByRole("switch", { name: /^Publish there/ }).props.accessibilityState.checked).toBe(false);
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByTestId("also-sync"));
    await fireEvent.press(screen.getByTestId("also-publish"));
    await fireEvent.press(screen.getByTestId("signin-browser"));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("https://cadenza.example.com", APP_TOKEN, { sync: true, publish: true }));
  });

  it("keeps the choice through the emailed code", async () => {
    mockFake.current = fakeClient({
      ...PUBLIC,
      "email-link": { attempt: "att1", expires: Date.now() + 600_000, resend_in: 30 },
      "app-token": { access_token: "acc", refresh_token: "ref", expires: 123 },
    });
    const onDone = jest.fn(async (_u: string, _t: unknown, _also: unknown) => undefined);
    await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    await fireEvent.press(await screen.findByTestId("also-sync"));
    await fireEvent.press(screen.getByTestId("use-email"));
    await fireEvent.changeText(screen.getByLabelText("Email"), "you@acme.dev");
    await fireEvent.press(screen.getByTestId("send-code"));
    await fireEvent.changeText(await screen.findByLabelText("Code"), "123456");
    await fireEvent.press(screen.getByTestId("code-signin"));
    await waitFor(() =>
      expect(onDone).toHaveBeenCalledWith("https://cadenza.example.com", expect.anything(), { sync: true, publish: false }),
    );
  });

  it("offers publishing only when a Local source can publish them", async () => {
    mockFake.current = fakeClient(PUBLIC);
    await render(<SignInScreen onDone={noop} onCancel={() => undefined} />);
    await connectWith("cadenza.example.com");
    expect(await screen.findByRole("switch", { name: /^Settings sync/ })).toBeTruthy();
    expect(screen.queryByRole("switch", { name: /^Publish there/ })).toBeNull();
  });

  it("offers a Local source for settings sync only, and starts over for another address", async () => {
    mockFake.current = fakeClient(PENDING_LOCAL);
    await render(<SignInScreen publishers={["Home"]} onDone={noop} onCancel={() => undefined} />);
    await connectWith("http://192.168.1.5:8080");
    await fireEvent.press(await screen.findByTestId("also-sync"));
    expect(screen.getByRole("switch", { name: /^Settings sync/ }).props.accessibilityState.checked).toBe(true);
    expect(screen.queryByRole("switch", { name: /^Publish there/ })).toBeNull();
    await fireEvent.press(screen.getByTestId("device-cancel"));
    await connectWith("http://192.168.1.5:8080");
    expect((await screen.findByRole("switch", { name: /^Settings sync/ })).props.accessibilityState.checked).toBe(false);
  });
});
