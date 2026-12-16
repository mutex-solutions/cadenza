import { afterAll, afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { AppState } from "react-native";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { signInInBrowser } from "../../native/browserSignIn";
import { useDiscovery } from "../../native/discovery";
import { fakeClient } from "../../test/source";
import { SignInScreen } from "./SignInScreen";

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
jest.mock("../../native/discovery", () => ({ useDiscovery: jest.fn(() => ({ servers: [], failed: false })) }));

const browser = jest.mocked(signInInBrowser);
const discovery = jest.mocked(useDiscovery);
const APP_TOKEN = { kind: "app" as const, access: "a", refresh: "r", expiresAt: 0 };
const EMPTY_DISCOVERY = { servers: [], failed: false };

async function typeUrl(url: string) {
  await fireEvent.changeText(screen.getByLabelText("Server address"), url);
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
  mockFake.baseUrls = [];
  discovery.mockReset();
  discovery.mockReturnValue(EMPTY_DISCOVERY);
});

describe("SignInScreen", () => {
  it("welcomes on first run, and offers Cancel only when it can cancel", async () => {
    await render(<SignInScreen first onDone={async () => undefined} />);
    expect(screen.getByRole("header", { name: "Cadenza" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Cancel" })).toBeNull();
    const onCancel = jest.fn();
    await render(<SignInScreen first={false} initialUrl="cz.example" onDone={async () => undefined} onCancel={onCancel} />);
    expect(screen.getByRole("header", { name: "Add a source" })).toBeTruthy();
    expect(screen.getByLabelText("Server address").props.value).toBe("cz.example");
    await fireEvent.press(screen.getByRole("button", { name: "Cancel" }));
    expect(onCancel).toHaveBeenCalled();
  });

  it("signs in in the browser and hands over the source", async () => {
    mockFake.current = fakeClient({ version: { mode: "public" } });
    browser.mockResolvedValue(APP_TOKEN);
    const onDone = jest.fn(async (_u: string, _t: unknown) => undefined);
    await render(<SignInScreen first onDone={onDone} />);
    await typeUrl("cadenza.example.com/");
    await fireEvent.press(screen.getByTestId("signin-browser"));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("https://cadenza.example.com", APP_TOKEN));
    expect(browser).toHaveBeenCalledWith("https://cadenza.example.com");
  });

  it("stays put when the browser is closed", async () => {
    mockFake.current = fakeClient({ version: { mode: "public" } });
    browser.mockResolvedValue(null);
    const onDone = jest.fn(async () => undefined);
    await render(<SignInScreen first onDone={onDone} />);
    await typeUrl("cadenza.example.com");
    await fireEvent.press(screen.getByTestId("signin-browser"));
    await waitFor(() => expect(browser).toHaveBeenCalled());
    expect(onDone).not.toHaveBeenCalled();
    expect(screen.getByTestId("signin-browser")).toBeEnabled();
  });

  it("says what's wrong with the address before calling anything", async () => {
    await render(<SignInScreen first onDone={async () => undefined} />);
    await typeUrl("http://cadenza.example.com");
    await fireEvent.press(screen.getByTestId("signin-browser"));
    expect(screen.getByText(/Use https:\/\/ for servers on the internet/)).toBeTruthy();
    expect(mockFake.baseUrls).toEqual([]);
    expect(browser).not.toHaveBeenCalled();
  });

  it("logs in with a password", async () => {
    mockFake.current = fakeClient({ version: { mode: "public", setup_needed: false }, login: { token: "sess" } });
    const onDone = jest.fn(async (_u: string, _t: unknown) => undefined);
    await render(<SignInScreen first onDone={onDone} />);
    await typeUrl("cadenza.example.com");
    expect(screen.getByTestId("login")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Sign in" })).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Password"), "hunter2");
    await fireEvent.press(screen.getByTestId("login"));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("https://cadenza.example.com", { kind: "password", token: "sess" }));
    expect(mockFake.current.call).toHaveBeenCalledWith("login", { body: { password: "hunter2" } });
    expect(screen.getByLabelText("Password").props.value).toBe("");
    expect(browser).not.toHaveBeenCalled();
  });

  it("tells a server with no password yet to set one, and shows a wrong password", async () => {
    mockFake.current = fakeClient({ version: { mode: "public", setup_needed: true } });
    const onDone = jest.fn(async () => undefined);
    await render(<SignInScreen first onDone={onDone} />);
    await typeUrl("cadenza.example.com");
    await fireEvent.changeText(screen.getByLabelText("Password"), "x");
    await fireEvent.press(screen.getByTestId("login"));
    expect(
      await screen.findByText(/This server has no password yet\. Open https:\/\/cadenza\.example\.com.* then sign in here\./),
    ).toBeTruthy();
    mockFake.current = fakeClient({ version: { mode: "public" }, login: new Error("Wrong password") });
    await fireEvent.press(screen.getByTestId("login"));
    expect(await screen.findByText("Wrong password")).toBeTruthy();
    expect(onDone).not.toHaveBeenCalled();
  });

  it("on a Local mode server asks a trusted device to approve this phone, then hands over the source", async () => {
    mockFake.current = fakeClient({
      version: { mode: "local" },
      "trusted-device-request": { request_id: "r1", code: "KQ7-4XM", secret: "s", expires: Date.now() + 600_000 },
      "trusted-device-poll": { status: "approved", token: "tok", device_id: "d9" },
    });
    const onDone = jest.fn(async (_u: string, _t: unknown) => undefined);
    await render(<SignInScreen first onDone={onDone} />);
    await typeUrl("http://192.168.1.5:8080");
    await fireEvent.press(screen.getByTestId("signin-browser"));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("http://192.168.1.5:8080", { kind: "password", token: "tok", deviceId: "d9" }));
    expect(browser).not.toHaveBeenCalled();
    expect(mockFake.current.call).toHaveBeenCalledWith("trusted-device-request", { body: { name: "Pixel 9 (Cadenza app)" } });
  });

  it("shows Approve this phone while waiting, and Cancel goes back to the form", async () => {
    // Fake timers so the poll's sleep doesn't outlive the test.
    jest.useFakeTimers();
    mockFake.current = fakeClient({
      version: { mode: "local" },
      "trusted-device-request": { request_id: "r1", code: "KQ7-4XM", secret: "s", expires: Date.now() + 600_000 },
      "trusted-device-poll": { status: "pending" },
    });
    await render(<SignInScreen first onDone={async () => undefined} />);
    await typeUrl("http://192.168.1.5:8080");
    await fireEvent.press(screen.getByTestId("signin-browser"));
    expect(await screen.findByRole("header", { name: "Approve this phone" })).toBeTruthy();
    expect(await screen.findByLabelText("Code KQ7-4XM")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("device-cancel"));
    expect(screen.getByLabelText("Server address")).toBeTruthy();
    expect(screen.queryByText("Approve this phone")).toBeNull();
    expect(screen.getByText(/isn't encrypted/)).toBeTruthy();
  });

  it("says it is looking on the network while scanning and nothing is found", async () => {
    discovery.mockReturnValue(EMPTY_DISCOVERY);
    await render(<SignInScreen first onDone={async () => undefined} />);
    expect(discovery).toHaveBeenCalledWith(true);
    expect(screen.getByText("Looking for servers on your network…")).toBeTruthy();
    expect(screen.queryByText("Found on this network")).toBeNull();
  });

  it("pauses discovery while the app is in the background and resumes when active", async () => {
    let onChange: ((state: string) => void) | null = null;
    const before = AppState.currentState;
    Object.defineProperty(AppState, "currentState", { value: "active", configurable: true });
    const remove = jest.fn();
    const spy = jest.spyOn(AppState, "addEventListener").mockImplementation((_type, handler) => {
      onChange = handler as unknown as (state: string) => void;
      return { remove } as unknown as ReturnType<typeof AppState.addEventListener>;
    });
    try {
      await render(<SignInScreen first onDone={async () => undefined} />);
      expect(discovery).toHaveBeenLastCalledWith(true);
      await act(async () => {
        onChange?.("background");
      });
      expect(discovery).toHaveBeenLastCalledWith(false);
      await act(async () => {
        onChange?.("active");
      });
      expect(discovery).toHaveBeenLastCalledWith(true);
    } finally {
      spy.mockRestore();
      Object.defineProperty(AppState, "currentState", { value: before, configurable: true });
    }
  });

  it("stops promising a scan when discovery reports a failure", async () => {
    discovery.mockReturnValue({ servers: [], failed: true });
    await render(<SignInScreen first onDone={async () => undefined} />);
    expect(screen.queryByText("Looking for servers on your network…")).toBeNull();
  });

  it("lists servers found on the network, fills the address on tap, and still waits for Continue", async () => {
    const found: DiscoveredServer[] = [
      { serverId: "home", name: "Home server", mode: "local", url: "http://192.168.1.5:7380", version: "0.2.4" },
      { serverId: "work", name: "Work", mode: "public", url: "https://work.local", version: "0.2.4" },
    ];
    discovery.mockImplementation((active: boolean) => ({ servers: active ? found : [], failed: false }));
    mockFake.current = fakeClient({ version: { mode: "public" } });
    browser.mockResolvedValue(APP_TOKEN);
    const onDone = jest.fn(async (_u: string, _t: unknown) => undefined);
    await render(<SignInScreen first onDone={onDone} />);

    expect(screen.getByText("Found on this network")).toBeTruthy();
    expect(screen.queryByText("Looking for servers on your network…")).toBeNull();
    expect(screen.getByText("Home server")).toBeTruthy();
    expect(screen.getByText("Local")).toBeTruthy();
    expect(screen.getByText("Work")).toBeTruthy();
    expect(screen.getByText("Public")).toBeTruthy();
    expect(screen.getByText("http://192.168.1.5:7380")).toBeTruthy();
    expect(screen.getByTestId("discovered-home")).toBeTruthy();
    expect(screen.getByTestId("discovered-work")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Home server, Local, http://192.168.1.5:7380" })).toBeTruthy();

    await fireEvent.press(screen.getByTestId("discovered-home"));
    expect(screen.getByLabelText("Server address").props.value).toBe("http://192.168.1.5:7380");
    expect(screen.getByText("Found on your network")).toBeTruthy();
    expect(discovery).toHaveBeenLastCalledWith(false);
    expect(screen.queryByText("Home server")).toBeNull();
    expect(mockFake.baseUrls).toEqual([]);
    expect(browser).not.toHaveBeenCalled();
    expect(onDone).not.toHaveBeenCalled();

    await fireEvent.press(screen.getByTestId("signin-browser"));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("http://192.168.1.5:7380", APP_TOKEN));
    expect(browser).toHaveBeenCalledWith("http://192.168.1.5:7380");
  });

  it("clears the found note when the address is edited by hand", async () => {
    const found: DiscoveredServer[] = [
      { serverId: "home", name: "Home server", mode: "local", url: "http://192.168.1.5:7380", version: "0.2.4" },
    ];
    discovery.mockImplementation((active: boolean) => ({ servers: active ? found : [], failed: false }));
    await render(<SignInScreen first onDone={async () => undefined} />);
    await fireEvent.press(screen.getByTestId("discovered-home"));
    expect(screen.getByText("Found on your network")).toBeTruthy();
    await typeUrl("https://cadenza.example.com");
    expect(screen.queryByText("Found on your network")).toBeNull();
    expect(screen.getByLabelText("Server address").props.value).toBe("https://cadenza.example.com");
  });

  it("restarts discovery when the address is cleared after choosing a server", async () => {
    const found: DiscoveredServer[] = [
      { serverId: "home", name: "Home server", mode: "local", url: "http://192.168.1.5:7380", version: "0.2.4" },
    ];
    discovery.mockImplementation((active: boolean) => ({ servers: active ? found : [], failed: false }));
    await render(<SignInScreen first onDone={async () => undefined} />);
    await fireEvent.press(screen.getByTestId("discovered-home"));
    expect(discovery).toHaveBeenLastCalledWith(false);
    await typeUrl("");
    expect(discovery).toHaveBeenLastCalledWith(true);
    expect(screen.getByText("Found on this network")).toBeTruthy();
    expect(screen.queryByText("Found on your network")).toBeNull();
  });
});
