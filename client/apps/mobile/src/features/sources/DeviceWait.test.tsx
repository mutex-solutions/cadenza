import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import type { DeviceSignIn } from "@cadenza/app-state";
import { fakeClient } from "../../test/source";
import { DeviceWait } from "./DeviceWait";
import { screenReaderProblems } from "../../test/a11y";

const mockFake = { current: fakeClient({}) };
jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<object>("@cadenza/app-transport"),
  createClient: () => mockFake.current.client,
}));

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
    expect(await screen.findByLabelText("Code KQ7-4XM")).toBeTruthy();
    await waitFor(() => expect(onApproved).toHaveBeenCalledWith({ token: "tok", deviceId: "d9" }));
    expect(mockFake.current.call).toHaveBeenCalledWith("trusted-device-request", {
      body: { name: "Pixel 9 (Cadenza app)", kind: "phone" },
    });
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says when it was denied and asks again", async () => {
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "denied" } });
    await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={noop} onCancel={() => undefined} />);
    expect(await screen.findByText(/was denied/)).toBeTruthy();
    mockFake.current = fakeClient({ "trusted-device-request": { ...REQ, code: "AAA-111" }, "trusted-device-poll": { status: "pending" } });
    jest.useFakeTimers();
    await fireEvent.press(screen.getByTestId("device-retry"));
    expect(await screen.findByLabelText("Code AAA-111")).toBeTruthy();
    expect(screen.getByText("Waiting for approval…")).toBeTruthy();
  });

  it("cancels, and stops polling", async () => {
    jest.useFakeTimers();
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "pending" } });
    const onCancel = jest.fn();
    const ui = await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={noop} onCancel={onCancel} />);
    await screen.findByLabelText("Code KQ7-4XM");
    await fireEvent.press(screen.getByTestId("device-cancel"));
    expect(onCancel).toHaveBeenCalled();
    await ui.unmount();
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
    await screen.findByLabelText("Code KQ7-4XM");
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
      .mockRejectedValueOnce(new Error("Couldn't save the sign-in on this phone"));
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
