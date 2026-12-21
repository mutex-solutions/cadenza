import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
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
  it("groups phones and browsers and signs out another one, not this one", async () => {
    const { call, toast } = await show({ "signin-devices": { devices: [phone, other] }, "signin-device-end": undefined });
    const phones = await screen.findByTestId("clients-phones");
    expect(within(phones).getByText("This phone")).toBeTruthy();
    expect(within(phones).getByText("this one")).toBeTruthy();
    expect(within(screen.getByTestId("clients-browsers")).getByText("Firefox")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Sign out Pixel" })).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Sign out Firefox" }));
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
    expect(await screen.findByText("No browser yet")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Sign out/ })).toBeNull();
  });
});
