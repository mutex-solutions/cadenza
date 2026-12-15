import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, InSource } from "../../test/source";
import { DevicesSection } from "./DevicesSection";

const NOW = Date.now();
const answers = (mode: string) => ({
  version: { mode },
  "trusted-devices": { devices: [{ id: "d1", name: "Galaxy Z Fold 8", created_at: NOW - 2 * 86_400_000, last_seen_at: 0 }] },
  "trusted-device-requests": {
    requests: [{ id: "r1", name: "Pixel 9 (Chrome)", code: "482 193", created_at: NOW, expires: NOW + 600_000 }],
  },
  "trusted-device-approve": (o: { body: { code: string } }) => ({
    id: "d2",
    name: o.body.code === "482 193" ? "Pixel 9 (Chrome)" : "Typed",
  }),
  "trusted-device-deny": undefined,
  "trusted-device-remove": undefined,
});

describe("DevicesSection", () => {
  it("lists approved devices and the ones waiting, and approves by the shown code", async () => {
    const { client, call } = fakeClient(answers("local"));
    await render(
      <InSource client={client}>
        <DevicesSection title="Devices" />
      </InSource>,
    );
    expect(await screen.findByText("Galaxy Z Fold 8")).toBeTruthy();
    expect(screen.getByText("approved 2 d ago")).toBeTruthy();
    expect(screen.getByText("Pixel 9 (Chrome) wants to connect and shows code 482 193.")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("device-approve-r1"));
    expect(await screen.findByText("Pixel 9 (Chrome) is connected")).toBeTruthy();
    expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "482 193" } });
  });
  it("approves a typed code, denies and removes", async () => {
    const { client, call } = fakeClient(answers("local"));
    await render(
      <InSource client={client}>
        <DevicesSection title="Devices" />
      </InSource>,
    );
    await screen.findByText("Galaxy Z Fold 8");
    await fireEvent.changeText(screen.getByLabelText("Or type the code"), " KQ7-4XM ");
    await fireEvent.press(screen.getByTestId("device-approve-code"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "KQ7-4XM" } }));
    await fireEvent.press(screen.getByTestId("device-deny-r1"));
    expect(await screen.findByText("Denied. Pixel 9 (Chrome) can't connect")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("device-remove-d1"));
    expect(await screen.findByText("Galaxy Z Fold 8 is signed out")).toBeTruthy();
    expect(call).toHaveBeenCalledWith("trusted-device-remove", { params: { id: "d1" } });
  });
  it("shows nothing on a server that signs in instead", async () => {
    const { client, call } = fakeClient(answers("public"));
    await render(
      <InSource client={client}>
        <DevicesSection title="Devices" />
      </InSource>,
    );
    await waitFor(() => expect(call).toHaveBeenCalledWith("version"));
    expect(screen.queryByText("Devices")).toBeNull();
    expect(call).not.toHaveBeenCalledWith("trusted-devices");
  });
});
