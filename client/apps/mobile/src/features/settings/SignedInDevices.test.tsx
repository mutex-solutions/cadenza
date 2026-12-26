import { describe, expect, it } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { tap, withClock } from "../../test/tap";
import { SignedInDevices } from "./SignedInDevices";

const NOW = Date.now();
const phone = { id: "d1", name: "Pixel", kind: "app", current: true, last_used_at: NOW };
const other = { id: "d2", name: "Firefox", kind: "browser", last_used_at: NOW };

async function show(answers: Record<string, unknown>) {
  const { client, call } = fakeClient({ "signin-devices": { devices: [phone] }, ...answers });
  const { Wrapper, shell } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client}>
        <SignedInDevices />
      </InSource>
    </Wrapper>,
  );
  return { call, toast: shell.toast };
}

describe("SignedInDevices", () => {
  it("follows a sign-in and a sign-out made on another device", async () => {
    let devices: object[] = [phone];
    const { client } = fakeClient({ "signin-devices": () => ({ devices }) });
    let changed = (_id: string, _kind?: string) => {};
    const { Wrapper, sources } = shellOf([]);
    Object.assign(sources, { onChange: (f: typeof changed) => ((changed = f), () => undefined) });
    await render(
      <Wrapper>
        <InSource client={client}>
          <SignedInDevices />
        </InSource>
      </Wrapper>,
    );
    expect(await screen.findByText("No browser yet.")).toBeTruthy();
    devices = [phone, other];
    await act(async () => changed("home", "device.signed_in"));
    expect(screen.getByText("Firefox")).toBeTruthy();
    devices = [phone];
    await act(async () => changed("home", "device.changed"));
    expect(screen.getByText("No browser yet.")).toBeTruthy();
  });

  it("approves a new phone by the code it shows, after showing what asked", async () => {
    const asked = { id: "r1", name: "Fold", code: "KQ7-4XM", kind: "phone", where: "203.0.113.7", created_at: NOW, expires: NOW + 600_000 };
    const { call, toast } = await show({ "trusted-device-lookup": asked, "trusted-device-approve": { id: "d3", name: "Fold" } });
    await fireEvent.press(await screen.findByTestId("approve-device"));
    await fireEvent.changeText(screen.getByTestId("approve-device-code"), " kq7-4xm ");
    await fireEvent.press(screen.getByTestId("approve-device-look"));
    expect(await screen.findByRole("header", { name: "Approve this device?" })).toBeTruthy();
    expect(call).toHaveBeenCalledWith("trusted-device-lookup", { body: { code: "kq7-4xm" } });
    expect(call).not.toHaveBeenCalledWith("trusted-device-approve", expect.anything());
    expect(screen.getByText("This server saw a phone ask just now, from 203.0.113.7.")).toBeTruthy();
    expect(screen.getByText(/It calls itself “Fold”/)).toBeTruthy();
    expect(screen.getByText(/Only approve a device you have in your hand/)).toBeTruthy();
    expect(screen.getByText(/It shows code KQ7-4XM/).props.accessibilityLabel).toMatch(/shows code K Q 7, 4 X M$/);
    await fireEvent.press(screen.getByTestId("approve-device-ok"));
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Fold is signed in to your account"));
    expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "KQ7-4XM" } });
  });

  it("a double tap on Continue doesn't approve what it finds", async () => {
    const asked = { id: "r1", name: "Fold", code: "KQ7-4XM", kind: "phone", created_at: NOW, expires: NOW + 600_000 };
    await withClock(async (later) => {
      const { call } = await show({ "trusted-device-lookup": asked, "trusted-device-approve": { id: "d3", name: "Fold" } });
      await fireEvent.press(await screen.findByTestId("approve-device"));
      await fireEvent.changeText(screen.getByTestId("approve-device-code"), "kq7-4xm");
      later(5000);
      await tap(screen.getByTestId("approve-device-look"));
      const approve = await screen.findByTestId("approve-device-ok");
      later(300);
      await tap(approve);
      expect(call).not.toHaveBeenCalledWith("trusted-device-approve", expect.anything());
      later(200);
      await tap(approve);
      expect(call).toHaveBeenCalledWith("trusted-device-approve", expect.anything());
    });
  });

  it("says a phone was approved by code, and doesn't offer it to sign the others out", async () => {
    await show({ "signin-devices": { devices: [{ ...phone, approved_by: "Firefox" }, other] } });
    expect(await screen.findByText(/approved by code on Firefox/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Sign out everywhere else" })).toBeNull();
  });

  it("groups phones and browsers and signs out another one after asking, not this one", async () => {
    const { call, toast } = await show({ "signin-devices": { devices: [phone, other] }, "signin-device-end": undefined });
    const phones = await screen.findByTestId("clients-phones");
    expect(within(phones).getByText("This phone")).toBeTruthy();
    expect(within(phones).getByText("this one")).toHaveProp("accessible", true);
    expect(within(screen.getByTestId("clients-browsers")).getByText("Firefox")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Sign out Pixel" })).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Sign out Firefox" }));
    expect(screen.getByRole("header", { name: "Sign out Firefox?" })).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("signin-device-end", expect.anything());
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(call).toHaveBeenCalledWith("signin-device-end", { params: { id: "d2" } });
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Firefox is signed out"));
  });

  it("offers to sign out everywhere else when another device is signed in", async () => {
    const { call } = await show({ "signin-devices": { devices: [phone, other] }, "signin-devices-end-others": undefined });
    await fireEvent.press(await screen.findByRole("button", { name: "Sign out everywhere else" }));
    expect(call).not.toHaveBeenCalledWith("signin-devices-end-others");
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(call).toHaveBeenCalledWith("signin-devices-end-others");
  });

  it("lists this phone under Phones even when its sign-in was recorded as a browser", async () => {
    await show({ "signin-devices": { devices: [{ ...phone, kind: "browser", name: "Browser" }, other] } });
    expect(within(await screen.findByTestId("clients-phones")).getByText("This phone")).toBeTruthy();
    expect(within(screen.getByTestId("clients-browsers")).queryByText("Browser")).toBeNull();
  });

  it("says when a group is empty and offers no sign-out when only this phone is signed in", async () => {
    await show({});
    expect(await screen.findByText("No browser yet.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Sign out/ })).toBeNull();
  });
});
