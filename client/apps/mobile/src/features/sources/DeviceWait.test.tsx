import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { fakeClient } from "../../test/source";
import { DeviceWait } from "./DeviceWait";

const mockFake = { current: fakeClient({}) };
jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<object>("@cadenza/app-transport"),
  createClient: () => mockFake.current.client,
}));

const REQ = { request_id: "r1", code: "KQ7-4XM", secret: "s", expires: Date.now() + 600_000 };

describe("DeviceWait", () => {
  it("asks to connect under this phone's name, shows the code and hands over the sign-in once approved", async () => {
    mockFake.current = fakeClient({
      "trusted-device-request": REQ,
      "trusted-device-poll": { status: "approved", token: "tok", device_id: "d9" },
    });
    const onApproved = jest.fn();
    await render(<DeviceWait url="http://cz.local" name="Pixel 9 (Cadenza app)" onApproved={onApproved} onCancel={() => undefined} />);
    expect(await screen.findByLabelText("Code KQ7-4XM")).toBeTruthy();
    expect(onApproved).toHaveBeenCalledWith({ token: "tok", deviceId: "d9" });
    expect(mockFake.current.call).toHaveBeenCalledWith("trusted-device-request", { body: { name: "Pixel 9 (Cadenza app)" } });
  });
  it("says when it was denied and asks again", async () => {
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "denied" } });
    await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={() => undefined} onCancel={() => undefined} />);
    expect(await screen.findByText(/was denied/)).toBeTruthy();
    mockFake.current = fakeClient({ "trusted-device-request": { ...REQ, code: "AAA-111" }, "trusted-device-poll": { status: "pending" } });
    await fireEvent.press(screen.getByTestId("device-retry"));
    expect(await screen.findByLabelText("Code AAA-111")).toBeTruthy();
    expect(screen.getByText("Waiting for approval…")).toBeTruthy();
  });
  it("cancels", async () => {
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "pending" } });
    const onCancel = jest.fn();
    await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={() => undefined} onCancel={onCancel} />);
    await fireEvent.press(screen.getByTestId("device-cancel"));
    expect(onCancel).toHaveBeenCalled();
  });
  it("offers Use a password instead only when given a way to it, and shows the connection note", async () => {
    mockFake.current = fakeClient({ "trusted-device-request": REQ, "trusted-device-poll": { status: "pending" } });
    await render(<DeviceWait url="http://cz.local" name="Pixel" onApproved={() => undefined} onCancel={() => undefined} />);
    expect(screen.queryByRole("button", { name: "Use a password instead" })).toBeNull();
    const onPassword = jest.fn();
    await render(
      <DeviceWait
        url="http://cz.local"
        name="Pixel"
        warning="Not encrypted"
        onApproved={() => undefined}
        onCancel={() => undefined}
        onPassword={onPassword}
      />,
    );
    expect(screen.getByText("Not encrypted")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Use a password instead" }));
    expect(onPassword).toHaveBeenCalled();
  });
});
