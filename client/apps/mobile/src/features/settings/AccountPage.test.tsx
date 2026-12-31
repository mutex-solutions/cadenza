import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react-native";
import { AppState, Linking } from "react-native";
import { ApiError } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { LOCAL, PUBLIC, showPage } from "../../test/settingsPage";
import { tap, withClock } from "../../test/tap";
import { AccountPage } from "./AccountPage";

const NOW = Date.now();
const ME = { owner_id: "o", role: "member", email: "old@acme.dev" };
const WAITS = { ...ME, pending_email: "new@acme.dev" };
const key = (id: string, name: string) => ({ id, name, synced: true, created_at: NOW - 3 * 86_400_000 });

const show = (answers: Record<string, unknown> = {}) =>
  showPage(<AccountPage />, { version: PUBLIC, me: ME, passkeys: { passkeys: [] }, ...answers });

afterEach(() => void jest.restoreAllMocks());

describe("Account", () => {
  it("holds the email, the passkeys, the security log and Delete account, as rows and no more", async () => {
    await show({ passkeys: { passkeys: [key("k1", "Pixel 9"), key("k2", "")] } });
    expect(await screen.findByRole("button", { name: "Email, old@acme.dev" })).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Pixel 9" })).toBeTruthy();
    // One without a name is still a row to press.
    expect(screen.getByRole("button", { name: "Passkey" })).toBeTruthy();
    expect(screen.getByLabelText("Recovery codes, On the web")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Security log" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Delete account" })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says which passkey and which codes are old, and opens the browser to make new ones", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    const passkeys = [{ ...key("k1", "Pixel 9"), legacy: true }, key("k2", "MacBook")];
    await show({ passkeys: { passkeys, old_recovery_codes: true } });
    await fireEvent.press(await screen.findByRole("button", { name: "Replace, Pixel 9, Old passkey" }));
    expect(open).toHaveBeenLastCalledWith("http://cz.local/settings/account");
    await fireEvent.press(screen.getByRole("button", { name: "Replace, Old recovery codes" }));
    expect(open).toHaveBeenCalledTimes(2);
    expect(screen.queryByTestId("old-passkey-k2")).toBeNull();
    expect(screen.queryByLabelText(/^Recovery codes/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("connects a company account in the browser, and says when it is connected", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    const { view } = await show({ passkeys: { passkeys: [], sso: { name: "Acme SSO", connected: false } } });
    await fireEvent.press(await screen.findByRole("button", { name: "Acme SSO, Connect" }));
    expect(open).toHaveBeenLastCalledWith("http://cz.local/settings/account");
    // The security log is a group of its own.
    const log = within(screen.getByTestId("security"));
    expect(log.getByTestId("security-log")).toBeTruthy();
    expect(log.queryByTestId("company-account")).toBeNull();
    await view.unmount();
    await show({ passkeys: { passkeys: [], sso: { name: "Acme SSO", connected: true } } });
    expect(await screen.findByLabelText("Acme SSO, Connected")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Acme SSO/ })).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("changes the email: a link goes to the new address, which then waits behind the row", async () => {
    let me: Record<string, string> = ME;
    const { call, shell } = await show({
      me: () => me,
      "email-address": (o: { body: { email: string } }) => {
        me = o.body.email === me.email ? ME : { ...ME, pending_email: o.body.email };
        return {};
      },
    });
    await fireEvent.press(await screen.findByTestId("email"));
    const sheet = within(screen.getByTestId("change-email-sheet"));
    await fireEvent.changeText(sheet.getByLabelText("New email"), " new@acme.dev ");
    await fireEvent.press(sheet.getByRole("button", { name: "Send link" }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Link sent to new@acme.dev. Open it to finish."));
    expect(call).toHaveBeenCalledWith("email-address", { body: { email: "new@acme.dev" } });
    await act(async () => undefined);
    await fireEvent.press(screen.getByTestId("email"));
    expect(screen.getByText("Waiting for you to verify new@acme.dev")).toBeTruthy();
    expect(screen.getByText("Check your inbox for the link. Until then, use old@acme.dev.")).toBeTruthy();

    await fireEvent.press(screen.getByRole("button", { name: /Cancel change/ }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Change cancelled. Your email stays old@acme.dev."));
    expect(call).toHaveBeenCalledWith("email-address", { body: { email: "old@acme.dev" } });
    expect(screen.queryByText(/Waiting for you to verify/)).toBeNull();
  });

  it("resends the link", async () => {
    const { call, shell } = await show({ me: WAITS, "email-verify-resend": {} });
    await fireEvent.press(await screen.findByTestId("email"));
    await fireEvent.press(screen.getByRole("button", { name: "Resend link" }));
    expect(call).toHaveBeenCalledWith("email-verify-resend");
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Link sent to new@acme.dev"));
    expect(screenReaderProblems()).toEqual([]);
  });

  it("offers to sign in again when the sign-in is too old, and leads to the source's page", async () => {
    const { sources, shell } = await show({
      me: WAITS,
      "email-address": new ApiError("forbidden", "this needs a sign-in from the last 10 minutes", 403),
    });
    await fireEvent.press(await screen.findByTestId("email"));
    await fireEvent.press(screen.getByRole("button", { name: /Cancel change/ }));
    expect(await screen.findByText("To change your email, sign in again first.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Sign in again" }));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "source-settings", source: "home" } }));
    expect(sources.signOut).toHaveBeenCalledWith("home", true);
  });

  it("drops the waiting address once the app is back from opening its link", async () => {
    const listen = jest.mocked(AppState.addEventListener).mockClear();
    let me: Record<string, string> = WAITS;
    await show({ me: () => me });
    await fireEvent.press(await screen.findByTestId("email"));
    expect(screen.getByText("Waiting for you to verify new@acme.dev")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("sheet-done"));
    me = { ...ME, email: "new@acme.dev" };
    await act(async () => listen.mock.calls.forEach(([, back]) => back("active")));
    expect(screen.getByRole("button", { name: "Email, new@acme.dev" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("email"));
    expect(screen.queryByText(/Waiting for you to verify/)).toBeNull();
  });

  it("says that invites to the email are stopped, and allows them again", async () => {
    let fails = true;
    const { call, shell } = await show({
      "invites-stopped": { email: "old@acme.dev" },
      "invites-allow": () => {
        if (fails) throw new ApiError("conflict", "this isn't your account's email", 409);
        return {};
      },
    });
    expect(await screen.findByText("Invites to this address are stopped.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Allow again" }));
    expect(await screen.findByText(/This isn't your account's email/i)).toBeTruthy();
    expect(screen.getByTestId("invites-stopped")).toBeTruthy();
    fails = false;
    await fireEvent.press(screen.getByRole("button", { name: "Allow again" }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Invites to old@acme.dev are allowed again"));
    expect(call).toHaveBeenLastCalledWith("invites-allow", { body: { email: "old@acme.dev" } });
    expect(screen.queryByTestId("invites-stopped")).toBeNull();
    expect(screen.queryByText(/This isn't your account's email/i)).toBeNull();
  });

  it.each([
    ["none are stopped", {}],
    ["the server is older", new ApiError("not_found", "no such route", 404)],
  ])("has no line about invites when %s", async (_, answer) => {
    const { call } = await show({ "invites-stopped": answer });
    expect(await screen.findByRole("button", { name: "Email, old@acme.dev" })).toBeTruthy();
    await waitFor(() => expect(call).toHaveBeenCalledWith("invites-stopped"));
    expect(screen.queryByTestId("invites-stopped")).toBeNull();
    expect(screen.queryByText(/no such route/i)).toBeNull();
  });

  it("drops the line about invites once the email is another one, and asks nothing without an email", async () => {
    const listen = jest.mocked(AppState.addEventListener).mockClear();
    let me: Record<string, string> = ME;
    let answers = true;
    const { call, view } = await show({
      me: () => me,
      "invites-stopped": () => {
        if (!answers) throw new ApiError("internal", "no answer", 500);
        return { email: "old@acme.dev" };
      },
    });
    expect(await screen.findByTestId("invites-stopped")).toBeTruthy();
    // The new address's link was opened in the browser, and nothing says whether that address is stopped.
    me = { ...ME, email: "new@acme.dev" };
    answers = false;
    await act(async () => listen.mock.calls.forEach(([, back]) => back("active")));
    expect(screen.getByRole("button", { name: "Email, new@acme.dev" })).toBeTruthy();
    await waitFor(() => expect(call.mock.calls.filter(([name]) => name === "invites-stopped")).toHaveLength(2));
    expect(screen.queryByTestId("invites-stopped")).toBeNull();
    await view.unmount();

    const none = await show({ me: { ...ME, email: "" } });
    expect(await screen.findByRole("button", { name: "Email, None" })).toBeTruthy();
    expect(none.call).not.toHaveBeenCalledWith("invites-stopped");
  });

  it("offers to add an email when the account has none", async () => {
    await show({ me: { ...ME, email: "" } });
    await fireEvent.press(await screen.findByRole("button", { name: "Email, None" }));
    expect(within(screen.getByTestId("change-email-sheet")).getByText("Add an email")).toBeTruthy();
  });

  it("shows only what waits on a server that sends no email", async () => {
    const { call, view } = await show({ version: LOCAL, me: { ...ME, role: "owner" } });
    await waitFor(() => expect(call).toHaveBeenCalledWith("me"));
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(call).not.toHaveBeenCalledWith("passkeys");
    await view.unmount();
    await show({ version: LOCAL, me: { ...WAITS, role: "owner" } });
    await fireEvent.press(await screen.findByTestId("email"));
    expect(screen.getByText("Waiting for you to verify new@acme.dev")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Cancel change/ })).toBeNull();
    expect(screen.queryByTestId("email-change")).toBeNull();
  });

  it("removes a passkey after asking in its sheet", async () => {
    let keys = [key("k1", "First"), key("k2", "Second")];
    const removed: string[] = [];
    const { shell } = await show({
      passkeys: () => ({ passkeys: keys }),
      "passkey-remove": (o: { params: { id: string } }) => {
        removed.push(o.params.id);
        keys = keys.filter((k) => k.id !== o.params.id);
      },
    });
    await fireEvent.press(await screen.findByTestId("passkey-k1"));
    expect(screen.getByLabelText(/^Added, \d+ \w+( \d{4})?$/)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("thing-act"));
    expect(screen.getByRole("header", { name: "Remove First?" })).toBeTruthy();
    expect(removed).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    await fireEvent.press(screen.getByTestId("thing-act"));
    await fireEvent.press(screen.getByTestId("thing-act"));
    await waitFor(() => expect(screen.queryByTestId("thing-sheet")).toBeNull());
    expect(removed).toEqual(["k1"]);
    expect(shell.toast).toHaveBeenCalledWith("Passkey removed");
    expect(screen.queryByTestId("passkey-k1")).toBeNull();
  });

  it("asks before it removes a passkey also after a double tap on Remove", () =>
    withClock(async (later) => {
      const { call } = await show({ passkeys: { passkeys: [key("k1", "First")] }, "passkey-remove": undefined });
      const row = await screen.findByTestId("passkey-k1");
      later(1000);
      await tap(row);
      later(1000);
      await tap(screen.getByTestId("thing-act"));
      later(200);
      await tap(screen.getByTestId("thing-act"));
      expect(call).not.toHaveBeenCalledWith("passkey-remove", expect.anything());
      later(500);
      await tap(screen.getByTestId("thing-act"));
      expect(call).toHaveBeenCalledWith("passkey-remove", { params: { id: "k1" } });
    }));

  it("opens the security log with the entries and their device details, and says why when it can't", async () => {
    const entries = [
      { id: "e1", at: NOW, kind: "signin", method: "passkey", device: "Firefox", where: "London" },
      { id: "e2", at: NOW - 60_000, kind: "signin_failed" },
    ];
    let offline = true;
    const { call } = await show({
      "security-log": () => {
        if (offline) throw new ApiError("offline", "Can't reach the server", 0);
        return { entries };
      },
    });
    const row = await screen.findByTestId("security-log");
    expect(call).not.toHaveBeenCalledWith("security-log");
    await fireEvent.press(row);
    expect(await screen.findByText("Can't reach the server.")).toBeTruthy();
    offline = false;
    await fireEvent.press(row);
    expect(await screen.findByRole("header", { name: "Security log" })).toBeTruthy();
    expect(screen.queryByText("Can't reach the server.")).toBeNull();
    expect(screen.getByText("Signed in with a passkey")).toBeTruthy();
    expect(screen.getByText("Firefox · London")).toBeTruthy();
    expect(screen.getByText("Failed sign-in")).toBeTruthy();
  });

  it.each(["member", "admin"])("offers Delete account to a %s, with the export first", async (role) => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await show({ me: { ...ME, role } });
    await fireEvent.press(await screen.findByTestId("delete-account"));
    await fireEvent.press(screen.getByRole("button", { name: /export/i }));
    expect(open).toHaveBeenCalledWith("http://cz.local/settings/data");
  });

  it.each(["owner", undefined])("hides Delete account when the role is %s", async (role) => {
    await show({ me: { ...ME, role } });
    await screen.findByTestId("email");
    expect(screen.queryByTestId("delete-account")).toBeNull();
  });
});
