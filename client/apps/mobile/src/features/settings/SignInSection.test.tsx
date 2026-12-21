import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { SignInSection } from "./SignInSection";
import { screenReaderProblems } from "../../test/a11y";

const NOW = Date.now();
const phone = { id: "d1", name: "Pixel", kind: "app", current: true, last_used_at: NOW };
const other = { id: "d2", name: "Firefox", kind: "browser", last_used_at: NOW };

async function show(answers: Record<string, unknown>) {
  const { client, call } = fakeClient({ passkeys: { passkeys: [] }, "signin-devices": { devices: [phone] }, ...answers });
  const { Wrapper, shell } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client}>
        <SignInSection title="Sign-in" />
      </InSource>
    </Wrapper>,
  );
  return { call, toast: shell.toast };
}

describe("SignInSection", () => {
  it("lists passkeys and lets you sign out another device, not this one", async () => {
    const { call, toast } = await show({
      passkeys: {
        passkeys: [
          { id: "k1", name: "Personal key", synced: true, created_at: NOW },
          { id: "k2", name: "USB key", synced: false, created_at: NOW },
        ],
      },
      "signin-devices": { devices: [phone, other] },
      "signin-device-end": undefined,
    });
    expect(await screen.findByText("Personal key")).toBeTruthy();
    expect(screen.getByText("USB key")).toBeTruthy();
    expect(screen.getByText("Pixel")).toBeTruthy();
    expect(screen.getByText("this one")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Sign out Pixel" })).toBeNull();
    expect(screen.getByText("Firefox")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Sign out Firefox" }));
    expect(call).toHaveBeenCalledWith("signin-device-end", { params: { id: "d2" } });
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Firefox is signed out"));
    expect(screenReaderProblems()).toEqual([]);
  });

  it("offers to sign out everywhere else when another device is signed in", async () => {
    const { call } = await show({ "signin-devices": { devices: [phone, other] }, "signin-devices-end-others": undefined });
    await fireEvent.press(await screen.findByRole("button", { name: "Sign out everywhere else" }));
    expect(call).toHaveBeenCalledWith("signin-devices-end-others");
  });

  it("says a phone was approved by code, and doesn't offer it to sign the others out", async () => {
    await show({ "signin-devices": { devices: [{ ...phone, approved_by: "Firefox" }, other] } });
    expect(await screen.findByText(/approved by code on Firefox/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Sign out everywhere else" })).toBeNull();
  });

  it("shows the empty passkeys row and no sign-out action when only this device is signed in", async () => {
    await show({});
    expect(await screen.findByText(/^None yet\. The safest way in/)).toBeTruthy();
    expect(screen.getByText("this one")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Sign out/ })).toBeNull();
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
    expect(screen.getByText(/It shows code KQ7-4XM/)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("approve-device-ok"));
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Fold is signed in to your account"));
    expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "KQ7-4XM" } });
  });

  it("denies a device, and says when no device shows that code", async () => {
    const asked = { id: "r1", name: "Firefox on Linux", code: "KQ7-4XM", kind: "browser", created_at: NOW, expires: NOW + 600_000 };
    const { call, toast } = await show({
      "trusted-device-lookup": (o: { body: { code: string } }) => {
        if (o.body.code !== asked.code) throw new Error("No device shows that code");
        return asked;
      },
      "trusted-device-deny": undefined,
    });
    await fireEvent.press(await screen.findByTestId("approve-device"));
    await fireEvent.changeText(screen.getByTestId("approve-device-code"), "ZZZ-999");
    await fireEvent.press(screen.getByTestId("approve-device-look"));
    expect(await screen.findByText("No device shows that code.")).toBeTruthy();
    await fireEvent.changeText(screen.getByTestId("approve-device-code"), "KQ7-4XM");
    await fireEvent.press(screen.getByTestId("approve-device-look"));
    await fireEvent.press(await screen.findByTestId("approve-device-deny"));
    await waitFor(() => expect(toast).toHaveBeenCalledWith("Denied. Firefox on Linux can't sign in"));
    expect(call).toHaveBeenCalledWith("trusted-device-deny", { body: { code: "KQ7-4XM" } });
  });

  it("opens the security log with the entries and their device details", async () => {
    const { call } = await show({
      "security-log": {
        entries: [
          { id: "e1", at: NOW, kind: "signin", method: "passkey", device: "Firefox", where: "London" },
          { id: "e2", at: NOW - 60_000, kind: "signin_failed" },
        ],
      },
    });
    const row = await screen.findByRole("button", { name: /^Security log/ });
    // Invites are admin-only; a member's log row doesn't promise them.
    expect(screen.getByRole("button", { name: "Security log, Sign-ins, failures and setting changes." })).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("security-log");
    await fireEvent.press(row);
    expect(await screen.findByRole("header", { name: "Security log" })).toBeTruthy();
    expect(screen.getByText("Signed in with a passkey")).toBeTruthy();
    expect(screen.getByText("Firefox · London")).toBeTruthy();
    expect(screen.getByText("Failed sign-in")).toBeTruthy();
  });
});
