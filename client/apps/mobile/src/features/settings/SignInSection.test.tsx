import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { SignInSection } from "./SignInSection";
import { screenReaderProblems } from "../../test/a11y";
import { tap, withClock } from "../../test/tap";

const NOW = Date.now();

async function show(answers: Record<string, unknown>) {
  const { client, call } = fakeClient({ passkeys: { passkeys: [] }, ...answers });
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
  it("lists passkeys, and leaves signed-in devices to Clients", async () => {
    const { call } = await show({
      passkeys: {
        old_recovery_codes: true,
        passkeys: [
          { id: "k1", name: "Personal key", synced: true, created_at: NOW },
          { id: "k2", name: "USB key", legacy: true, synced: false, created_at: NOW },
        ],
      },
    });
    expect(await screen.findByText("Personal key")).toBeTruthy();
    expect(screen.getByText("USB key")).toBeTruthy();
    expect(screen.getByText(/May not ask for your PIN/)).toBeTruthy();
    expect(screen.getByText(/Make new recovery codes/)).toBeTruthy();
    expect(screen.queryByText("Signed-in devices")).toBeNull();
    expect(call).not.toHaveBeenCalledWith("signin-devices");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("removes one passkey after a double tap on Remove, not also the next one, which moves up", async () => {
    const key = (id: string, name: string) => ({ id, name, synced: true, created_at: NOW });
    let keys = [key("k1", "First"), key("k2", "Second")];
    const removed: unknown[] = [];
    await withClock(async (later) => {
      await show({
        passkeys: () => ({ passkeys: keys }),
        "passkey-remove": (o: { params: { id: string } }) => {
          removed.push(o.params.id);
          keys = keys.filter((k) => k.id !== o.params.id);
          return {};
        },
      });
      await screen.findByText("First");
      later(5000);
      await tap(screen.getByRole("button", { name: "Remove passkey First" }));
      await waitFor(() => expect(screen.queryByText("First")).toBeNull());
      later(300);
      await tap(screen.getByRole("button", { name: "Remove passkey Second" }));
      expect(removed).toEqual(["k1"]);
      later(200);
      await tap(screen.getByRole("button", { name: "Remove passkey Second" }));
      await waitFor(() => expect(removed).toEqual(["k1", "k2"]));
    });
  });

  it("shows the empty passkeys row", async () => {
    await show({});
    expect(await screen.findByText(/^None yet\. The safest way to sign in/)).toBeTruthy();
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
