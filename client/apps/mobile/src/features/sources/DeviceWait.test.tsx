import { afterEach, describe, expect, it, jest } from "@jest/globals";
import type { ReactElement } from "react";
import { PlainError } from "@cadenza/app-transport";
import { act, fireEvent, render as renderBare, screen, waitFor } from "@testing-library/react-native";
import type { DeviceSignIn } from "@cadenza/app-state";
import { SafeArea } from "../../test/safeArea";
import { fakeClient } from "../../test/source";
import { networkThatSendsOn } from "../../test/sendsOn";
import { DeviceWait } from "./DeviceWait";
import { screenReaderProblems } from "../../test/a11y";

const render = (ui: ReactElement) => renderBare(ui, { wrapper: SafeArea });

const mockFake = { current: fakeClient({}) };
/** What each client was made with. */
const mockMade: { token: () => string | null; fetch?: typeof fetch }[] = [];
jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<object>("@cadenza/app-transport"),
  createClient: (o: { token: () => string | null }) => (mockMade.push(o), mockFake.current.client),
}));
jest.mock("../../native/installId", () => ({ installIdFor: async (url: string) => `install-for-${url}` }));

const REQ = { request_id: "r1", code: "KQ7-4XM", secret: "s", expires: Date.now() + 600_000 };
const saved = () => jest.fn(async (_s: DeviceSignIn) => undefined);
const noop = async () => undefined;

afterEach(() => {
  jest.useRealTimers();
});

describe("DeviceWait", () => {
  it("asks to connect under this phone's name, shows the code and hands over the sign-in once approved", async () => {
    mockFake.current = fakeClient({
      "trusted-device-request": REQ,
      "trusted-device-poll": { status: "approved", token: "tok", device_id: "d9" },
    });
    const onApproved = saved();
    await render(<DeviceWait url="http://cz.local" name="Pixel 9 (Cadenza app)" onApproved={onApproved} onCancel={() => undefined} />);
    const code = await screen.findByLabelText("Code K Q 7, 4 X M");
    expect(code.props.accessibilityLiveRegion).toBe("polite");
    await waitFor(() => expect(onApproved).toHaveBeenCalledWith({ token: "tok", deviceId: "d9" }));
    expect(mockFake.current.call).toHaveBeenCalledWith("trusted-device-request", {
      body: { name: "Pixel 9 (Cadenza app)", install_id: "install-for-http://cz.local", kind: "phone" },
    });
    expect(screenReaderProblems()).toEqual([]);
    // Signed in: there is nothing left to cancel.
    expect(mockFake.current.call).not.toHaveBeenCalledWith("trusted-device-cancel", expect.anything());
  });

  it("on a Public mode server, says to type the code on a device signed in to your account", async () => {
    jest.useFakeTimers();
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "pending" } });
    await render(<DeviceWait url="https://cz.work" name="Pixel" account onApproved={noop} onCancel={() => undefined} />);
    expect(screen.getByRole("header", { name: "Sign in with a code" })).toBeTruthy();
    expect(screen.getByText(/choose Approve device and type this code/)).toBeTruthy();
    expect(await screen.findByLabelText("Code K Q 7, 4 X M")).toBeTruthy();
  });

  it("shows which account the phone joined before saving it, and signs out again if it isn't yours", async () => {
    mockFake.current = fakeClient({
      "trusted-device-request": REQ,
      "trusted-device-poll": {
        status: "approved",
        token: "cz_at_1",
        refresh_token: "cz_rt_1",
        device_id: "d9",
        account: "ana@example.com",
      },
      logout: undefined,
    });
    const onApproved = saved();
    await render(<DeviceWait url="https://cz.work" name="Pixel" account onApproved={onApproved} onCancel={() => undefined} />);
    expect(await screen.findByText("You're signed in as ana@example.com.")).toBeTruthy();
    expect(onApproved).not.toHaveBeenCalled();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByTestId("device-not-me"));
    await waitFor(() => expect(mockFake.current.call).toHaveBeenCalledWith("logout"));
    // The sign-in that is given back goes to its source only.
    const went = networkThatSendsOn();
    const send = mockMade.find((o) => o.token() === "cz_at_1")?.fetch ?? globalThis.fetch;
    await expect(send("https://cz.work/api/v1/auth/logout", { method: "POST" })).rejects.toThrow();
    expect(went).toEqual([]);
    jest.restoreAllMocks();
    await waitFor(() => expect(mockFake.current.call.mock.calls.filter(([name]) => name === "trusted-device-request")).toHaveLength(2));
    await fireEvent.press(await screen.findByTestId("device-continue"));
    await waitFor(() => expect(onApproved).toHaveBeenCalledWith(expect.objectContaining({ token: "cz_at_1", account: "ana@example.com" })));
  });

  it("says when it was denied and asks again", async () => {
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "denied" } });
    await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={noop} onCancel={() => undefined} />);
    expect(await screen.findByText(/was denied/)).toBeTruthy();
    mockFake.current = fakeClient({ "trusted-device-request": { ...REQ, code: "AAA-111" }, "trusted-device-poll": { status: "pending" } });
    jest.useFakeTimers();
    await fireEvent.press(screen.getByTestId("device-retry"));
    expect(await screen.findByLabelText("Code A A A, 1 1 1")).toBeTruthy();
    expect(screen.getByText("Waiting for approval…")).toBeTruthy();
  });

  it("cancels: stops polling and tells the server, so the code can't be approved later", async () => {
    jest.useFakeTimers();
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "pending" } });
    const onCancel = jest.fn();
    const ui = await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={noop} onCancel={onCancel} />);
    await screen.findByLabelText("Code K Q 7, 4 X M");
    await fireEvent.press(screen.getByTestId("device-cancel"));
    expect(onCancel).toHaveBeenCalled();
    await ui.unmount();
    expect(mockFake.current.call).toHaveBeenCalledWith("trusted-device-cancel", { params: { id: "r1" }, body: { secret: "s" } });
    const polls = mockFake.current.call.mock.calls.filter(([n]) => n === "trusted-device-poll").length;
    await act(async () => {
      jest.advanceTimersByTime(10_000);
    });
    expect(mockFake.current.call.mock.calls.filter(([n]) => n === "trusted-device-poll").length).toBe(polls);
  });

  it("drops an approval that answers after the screen was left (Cancel or the password)", async () => {
    let answer: (v: unknown) => void = () => undefined;
    mockFake.current = fakeClient({
      "trusted-device-request": REQ,
      "trusted-device-poll": () => new Promise((r) => (answer = r)),
    });
    const onApproved = saved();
    const ui = await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={onApproved} onCancel={() => undefined} />);
    await screen.findByLabelText("Code K Q 7, 4 X M");
    await ui.unmount();
    await act(async () => answer({ status: "approved", token: "late", device_id: "d1" }));
    expect(onApproved).not.toHaveBeenCalled();
  });

  it("says when the approved phone couldn't be saved, and Try again saves it again", async () => {
    mockFake.current = fakeClient({
      "trusted-device-request": REQ,
      "trusted-device-poll": { status: "approved", token: "tok", device_id: "d9" },
    });
    const onApproved = jest
      .fn(async (_s: DeviceSignIn) => undefined)
      .mockRejectedValueOnce(new PlainError("Couldn't save the sign-in on this phone"));
    await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={onApproved} onCancel={() => undefined} />);
    expect(await screen.findByText("Couldn't save the sign-in on this phone.")).toBeTruthy();
    expect(screen.queryByText("Waiting for approval…")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(onApproved).toHaveBeenCalledTimes(2));
    expect(onApproved).toHaveBeenLastCalledWith({ token: "tok", deviceId: "d9" });
    expect(screen.getByTestId("device-cancel")).toBeTruthy();
  });

  it("offers Use a password instead only when given a way to it, and shows the connection note", async () => {
    jest.useFakeTimers();
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "pending" } });
    await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={noop} onCancel={() => undefined} />);
    expect(screen.queryByRole("button", { name: "Use a password instead" })).toBeNull();
    const onPassword = jest.fn();
    await render(
      <DeviceWait
        url="http://cz.local"
        name="Pixel"
        warning="Not encrypted"
        onApproved={noop}
        onCancel={() => undefined}
        onPassword={onPassword}
      />,
    );
    expect(screen.getByText("Not encrypted")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Use a password instead" }));
    expect(onPassword).toHaveBeenCalled();
  });
});
