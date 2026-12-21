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

  it("shows the empty passkeys row and no sign-out action when only this device is signed in", async () => {
    await show({});
    expect(await screen.findByText(/^None yet\. The safest way in/)).toBeTruthy();
    expect(screen.getByText("this one")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Sign out/ })).toBeNull();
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
