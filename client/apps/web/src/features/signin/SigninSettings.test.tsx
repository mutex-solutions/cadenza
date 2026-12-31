import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { navigate } from "../../app/router.tsx";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AccountEmailPanel } from "./AccountEmailPanel.tsx";
import { DevicesPanel } from "./DevicesPanel.tsx";
import { PasskeyBanner } from "./PasskeyBanner.tsx";
import { PasskeysPanel } from "./PasskeysPanel.tsx";
import { RecoveryCodesDialog } from "./RecoveryCodesDialog.tsx";
import { SecurityLog } from "./SecurityLog.tsx";
import { SigninSettings } from "./SigninSettings.tsx";
import { SigninMethodsPanel } from "./SigninMethodsPanel.tsx";
import { speaks } from "../../app/test/spoken.ts";
import { stubPasskeys } from "./webauthn.fake.ts";

afterEach(() => vi.unstubAllGlobals());

const say = vi.fn();

const settings = {
  passkey: true,
  email_link: true,
  password: false,
  mail_ready: true,
  owner_password: true,
  redirect_uri: "https://cadenza.example.com/auth/sso/callback",
  sso: { on: false, name: "", issuer: "", client_id: "" },
};

const olderServer = { "GET /api/v1/version": () => ({ body: { server: "0.3.3" } }) };

describe("Settings → Sign-in", () => {
  it("switches a method and sets up company SSO", async () => {
    let saved: Record<string, unknown> = {};
    const { services } = makeServices({
      ...olderServer,
      "GET /api/v1/auth/settings": () => ({ body: settings }),
      "POST /api/v1/auth/settings": (c) => {
        saved = c.body as Record<string, unknown>;
        return { body: { ...settings, ...saved } };
      },
    });
    renderWith(<SigninMethodsPanel />, services);
    fireEvent.click(await screen.findByRole("switch", { name: "Email code" }));
    await waitFor(() => expect(saved.email_link).toBe(false));

    fireEvent.click(screen.getByRole("button", { name: /Company SSO/ }));
    const sheet = screen.getByRole("dialog", { name: "Company SSO" });
    expect(within(sheet).getByText(settings.redirect_uri)).toBeTruthy();
    fireEvent.click(within(sheet).getByRole("button", { name: "Save" }));
    expect(await within(sheet).findByText("The issuer URL is required.")).toBeTruthy();
    fireEvent.change(within(sheet).getByLabelText("Issuer URL"), { target: { value: "http://id.acme.dev" } });
    fireEvent.click(within(sheet).getByRole("button", { name: "Save" }));
    expect(await within(sheet).findByText("The issuer must be an https address.")).toBeTruthy();

    fireEvent.change(within(sheet).getByLabelText("Name on the button"), { target: { value: "Acme SSO" } });
    fireEvent.change(within(sheet).getByLabelText("Issuer URL"), { target: { value: "https://id.acme.dev/realms/acme" } });
    fireEvent.change(within(sheet).getByLabelText("Client ID"), { target: { value: "cadenza" } });
    fireEvent.change(within(sheet).getByLabelText("Client secret"), { target: { value: "s3cret" } });
    fireEvent.change(within(sheet).getByLabelText("Who can join (email domains)"), { target: { value: "acme.dev" } });
    fireEvent.click(within(sheet).getByRole("switch", { name: "SSO only" }));
    fireEvent.click(within(sheet).getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Acme SSO · acme.dev · SSO only")).toBeTruthy();
    expect(saved.sso).toMatchObject({ on: true, client_secret: "s3cret", domains: ["acme.dev"], only: true });
    expect(screen.getByRole("switch", { name: "Email code" }).getAttribute("aria-checked")).toBe("false");
  });

  it.each([
    ["a newer server", ["one-setting"], "/api/v1/auth/settings/change"],
    ["an older server", [], "/api/v1/auth/settings"],
  ])("a page opened long ago doesn't undo another admin's change, on %s", async (_name, features, path) => {
    let current = settings;
    const save = (c: { body?: unknown }) => {
      current = { ...current, ...(c.body as object) };
      return { body: current };
    };
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { features } }),
      "GET /api/v1/auth/settings": () => ({ body: current }),
      "POST /api/v1/auth/settings": save,
      "POST /api/v1/auth/settings/change": save,
    });
    renderWith(<SigninMethodsPanel />, services);
    const password = await screen.findByRole("switch", { name: "Password" });
    current = { ...current, email_link: false }; // another admin, meanwhile
    fireEvent.click(password);
    await waitFor(() => expect(current.password).toBe(true));
    expect(current.email_link).toBe(false);
    await waitFor(() => expect(screen.getByRole("switch", { name: "Email code" }).getAttribute("aria-checked")).toBe("false"));
    const sent = f.calls.filter((c) => c.method === "POST");
    expect(sent.map((c) => c.url)).toEqual([path]);
    if (features.length) expect(sent[0]?.body).toEqual({ password: true });
  });

  it("the company SSO form keeps a switch another admin changed while it was open", async () => {
    let current: typeof settings = settings;
    const save = (c: { body?: unknown }) => ({ body: (current = { ...current, ...(c.body as object) }) });
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["one-setting"] } }),
      "GET /api/v1/auth/settings": () => ({ body: current }),
      "POST /api/v1/auth/settings": save,
      "POST /api/v1/auth/settings/change": save,
    });
    renderWith(<SigninMethodsPanel />, services);
    fireEvent.click(await screen.findByRole("button", { name: /Company SSO/ }));
    const sheet = screen.getByRole("dialog", { name: "Company SSO" });
    current = { ...current, password: true }; // another admin, meanwhile
    fireEvent.change(within(sheet).getByLabelText("Name on the button"), { target: { value: "Acme SSO" } });
    fireEvent.change(within(sheet).getByLabelText("Issuer URL"), { target: { value: "https://id.acme.dev" } });
    fireEvent.click(within(sheet).getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Acme SSO")).toBeTruthy();
    expect(current.password).toBe(true);
  });

  it("saves nothing and says so when the server can't say whether it takes one setting alone", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ status: 400, body: { error: { kind: "invalid", message: "version unavailable" } } }),
      "GET /api/v1/auth/settings": () => ({ body: settings }),
      "POST /api/v1/auth/settings": () => ({ body: settings }),
    });
    renderWith(<SigninMethodsPanel />, services);
    fireEvent.click(await screen.findByRole("switch", { name: "Password" }));
    expect(await screen.findByText("Version unavailable.")).toBeTruthy();
    expect(f.calls.filter((c) => c.method === "POST")).toEqual([]);
  });

  it("says beside the switch why it stays on, and leaves it on", async () => {
    const message = "Add a passkey or a password first.";
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["one-setting"] } }),
      "GET /api/v1/auth/settings": () => ({ body: settings }),
      "POST /api/v1/auth/settings/change": () => ({ status: 400, body: { error: { kind: "invalid", message } } }),
    });
    renderWith(<SigninMethodsPanel />, services);
    const email = await screen.findByRole("switch", { name: "Email code" });
    fireEvent.click(email);
    const said = await screen.findByText(message);
    expect(email.getAttribute("aria-checked")).toBe("true");
    const after = (a: Node, b: Node) => !!(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
    expect(after(email, said)).toBe(true);
    expect(after(said, screen.getByRole("switch", { name: "Password" }))).toBe(true);
  });

  it("shows what the server has after two switches in a row, also when the first answer comes last", async () => {
    let current = settings;
    const slow = Promise.withResolvers<void>();
    let calls = 0;
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["one-setting"] } }),
      "GET /api/v1/auth/settings": () => ({ body: current }),
      "POST /api/v1/auth/settings/change": (c) => {
        current = { ...current, ...(c.body as object) };
        const answer = { body: current };
        return ++calls === 1 ? slow.promise.then(() => answer) : answer;
      },
    });
    renderWith(<SigninMethodsPanel />, services);
    fireEvent.click(await screen.findByRole("switch", { name: "Email code" }));
    await waitFor(() => expect(calls).toBe(1));
    fireEvent.click(screen.getByRole("switch", { name: "Password" }));
    await act(async () => new Promise((r) => setTimeout(r, 0)));
    await act(async () => slow.resolve());
    await waitFor(() => expect(screen.getByRole("switch", { name: "Email code" }).getAttribute("aria-checked")).toBe("false"));
    expect(screen.getByRole("switch", { name: "Password" }).getAttribute("aria-checked")).toBe(String(current.password));
  });

  it("brings what is wrong with the issuer into view at every press of Save", async () => {
    const scroll = vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(() => {});
    try {
      const { services } = makeServices({ "GET /api/v1/auth/settings": () => ({ body: settings }) });
      renderWith(<SigninMethodsPanel />, services);
      fireEvent.click(await screen.findByRole("button", { name: /Company SSO/ }));
      const sheet = screen.getByRole("dialog", { name: "Company SSO" });
      scroll.mockClear();
      for (const times of [1, 2]) {
        fireEvent.click(within(sheet).getByRole("button", { name: "Save" }));
        expect(within(sheet).getByRole("alert").textContent).toMatch(/^The issuer URL is required/);
        expect(scroll).toHaveBeenCalledTimes(times);
      }
    } finally {
      scroll.mockRestore();
    }
  });

  it("says an owner set up by email has no password, and how to set one when passwords are on", async () => {
    let current = { ...settings, owner_password: false };
    const { services } = makeServices({
      ...olderServer,
      "GET /api/v1/auth/settings": () => ({ body: current }),
      "POST /api/v1/auth/settings": (c) => {
        current = { ...current, ...(c.body as object) };
        return { body: current };
      },
    });
    renderWith(<SigninMethodsPanel methods={["email", "passkey"]} />, services);
    expect(await screen.findByText("Off. The owner signs in with an email code or a passkey.")).toBeTruthy();
    fireEvent.click(screen.getByRole("switch", { name: "Password" }));
    expect(
      await screen.findByText(
        "On, but the owner has no password. Set one on the server (cadenza-server owner reset-password); it needs a passkey too.",
      ),
    ).toBeTruthy();
  });

  it("says the owner's own password still works while it has no passkey, with passwords off", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/settings": () => ({ body: { ...settings, owner_password_only: true } }) });
    renderWith(<SigninMethodsPanel />, services);
    expect(
      await screen.findByText("Off for everyone, but the owner's own password still works alone until the owner adds a passkey."),
    ).toBeTruthy();
  });

  it.each([
    [{ owner_password_only: true }, "On. The owner's own password works alone until the owner adds a passkey."],
    [{ passkey: true }, "On. It needs a passkey too."],
    [{ passkey: false }, "On, but it needs a passkey too, and passkeys are off: no one can sign in with it."],
  ])("says what a password needs while passwords are on: %o", async (extra, hint) => {
    const { services } = makeServices({ "GET /api/v1/auth/settings": () => ({ body: { ...settings, password: true, ...extra } }) });
    renderWith(<SigninMethodsPanel />, services);
    expect(await screen.findByText(hint)).toBeTruthy();
  });

  it.each([
    [{ passkey: true }, "Off. When on, it needs a passkey too."],
    [{ passkey: false }, "Off. When on, it needs a passkey too, and passkeys are off."],
    [{ owner_password: false, email_link: false }, "Off. The owner signs in with a passkey."],
    [{ owner_password: false, mail_ready: false }, "Off. The owner signs in with a passkey."],
    [{ owner_password: false, passkey: false }, "Off. The owner signs in with an email code."],
    [
      { owner_password: false, email_link: false, sso: { ...settings.sso, on: true } },
      "Off. The owner signs in with a passkey or company SSO.",
    ],
    [{ owner_password: false, passkey: false, mail_ready: false }, "Off."],
    [
      { owner_password: false, password: true, passkey: false },
      "On, but it needs a passkey too, and passkeys are off: no one can sign in with it.",
    ],
  ])("recommends beside the password only ways that are on: %o", async (extra, hint) => {
    const { services } = makeServices({ "GET /api/v1/auth/settings": () => ({ body: { ...settings, ...extra } }) });
    renderWith(<SigninMethodsPanel methods={["email", "passkey"]} />, services);
    expect(await screen.findByText(hint)).toBeTruthy();
  });

  it.each([{ methods: undefined }, { methods: ["email"] }])(
    "does not promise a passkey unless the server offers it: %j",
    async ({ methods }) => {
      const { services } = makeServices({ "GET /api/v1/auth/settings": () => ({ body: { ...settings, owner_password: false } }) });
      renderWith(<SigninMethodsPanel methods={methods} />, services);
      await screen.findByRole("switch", { name: "Password" });
      expect(screen.getByText("Off. The owner signs in with an email code.")).toBeTruthy();
    },
  );

  it("says members cannot use passkeys while company SSO is required", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/settings": () => ({ body: { ...settings, sso: { on: true, only: true } } }) });
    renderWith(<SigninMethodsPanel />, services);
    await screen.findByRole("switch", { name: "Passkeys" });
    expect(screen.getByText("Members can't sign in with a passkey while company SSO is required.")).toBeTruthy();
  });

  it("shows a pending email address and resends its verification email", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "member", email: "old@acme.dev", pending_email: "new@acme.dev" } }),
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [] } }),
      "POST /api/v1/auth/email/verify/resend": () => ({ body: {} }),
    });
    renderWith(<SigninSettings />, services);
    expect(await screen.findByText(/Waiting for you to verify new@acme.dev/)).toBeTruthy();
    expect(screen.getByText(/Until then, use old@acme.dev/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Resend link" }));
    expect(await screen.findByText("Link sent to new@acme.dev")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email/verify/resend")).toHaveLength(1);
  });

  it("changes the email: a link goes to the new address, which then waits to be verified", async () => {
    let me: Record<string, string> = { owner_id: "o", role: "member", email: "old@acme.dev" };
    const { services, f } = makeServices({
      "GET /api/v1/me": () => ({ body: me }),
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [] } }),
      "POST /api/v1/auth/email-address": (c) => {
        const email = (c.body as { email: string }).email;
        me = email === me.email ? { ...me, pending_email: "" } : { ...me, pending_email: email };
        return { body: {} };
      },
    });
    renderWith(<SigninSettings />, services);
    expect(await screen.findByText("old@acme.dev")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Change email" }));
    const form = screen.getByRole("form", { name: "Change email" });
    fireEvent.change(within(form).getByLabelText("New email"), { target: { value: "not an address" } });
    fireEvent.click(within(form).getByRole("button", { name: "Send link" }));
    expect(await within(form).findByText("Enter an email like you@acme.dev")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email-address")).toHaveLength(0);

    fireEvent.change(within(form).getByLabelText("New email"), { target: { value: " new@acme.dev " } });
    fireEvent.click(within(form).getByRole("button", { name: "Send link" }));
    expect(await screen.findByText("Link sent to new@acme.dev. Open it to finish.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email-address")[0]?.body).toEqual({ email: "new@acme.dev" });
    expect(await screen.findByText(/Waiting for you to verify new@acme.dev/)).toBeTruthy();
    expect(screen.queryByRole("form", { name: "Change email" })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Cancel change" }));
    expect(await screen.findByText("Change cancelled. Your email stays old@acme.dev.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email-address")[1]?.body).toEqual({ email: "old@acme.dev" });
    await waitFor(() => expect(screen.queryByText(/Waiting for you to verify/)).toBeNull());
  });

  it("drops the waiting address once its link was opened in another tab", async () => {
    let me: Record<string, string> = { owner_id: "o", role: "member", email: "old@acme.dev", pending_email: "new@acme.dev" };
    const { services } = makeServices({
      "GET /api/v1/me": () => ({ body: me }),
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [] } }),
    });
    renderWith(<SigninSettings />, services);
    expect(await screen.findByText(/Waiting for you to verify new@acme.dev/)).toBeTruthy();
    me = { owner_id: "o", role: "member", email: "new@acme.dev" };
    fireEvent.focus(window);
    expect(await screen.findByText("new@acme.dev")).toBeTruthy();
    expect(screen.queryByText(/Waiting for you to verify/)).toBeNull();
  });

  it("says that invites to the email are stopped, and allows them again", async () => {
    let stopped = true;
    let fails = true;
    const { services, f } = makeServices({
      "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "member", email: "mai@acme.dev" } }),
      "GET /api/v1/account/invites-stopped": () => ({ body: stopped ? { email: "mai@acme.dev" } : {} }),
      "POST /api/v1/account/invites-allow": () => {
        if (fails) return { status: 409, body: { error: { kind: "conflict", message: "this isn't your account's email" } } };
        stopped = false;
        return { body: {} };
      },
    });
    renderWith(<SigninSettings />, services);
    expect(await screen.findByText("Invites to this address are stopped.")).toBeTruthy();
    const allow = screen.getByRole("button", { name: "Allow again" });
    const row = allow.closest("li");
    fireEvent.click(allow);
    expect(await screen.findByText(/This isn't your account's email/i)).toBeTruthy();
    expect(screen.getByText("Invites to this address are stopped.")).toBeTruthy();
    fails = false;
    fireEvent.click(allow);
    const said = await screen.findByText("Invites to mai@acme.dev are allowed again");
    expect(said.getAttribute("role")).toBe("status");
    // Its row and the button's place stay, so nothing below moves under the pointer; the button is out of reach.
    expect(said.closest("li")).toBe(row);
    expect(allow.isConnected).toBe(true);
    expect(allow.style.visibility).toBe("hidden");
    expect(screen.queryByRole("button", { name: "Allow again" })).toBeNull();
    expect(f.of("POST", "/api/v1/account/invites-allow")[1]?.body).toEqual({ email: "mai@acme.dev" });
    expect(screen.queryByText(/are stopped/)).toBeNull();
    // Stopped once more from an email in another tab.
    stopped = true;
    fireEvent.focus(window);
    expect(await screen.findByText("Invites to this address are stopped.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Allow again" })).toBeTruthy();
    expect(screen.queryByText(/are allowed again/)).toBeNull();
  });

  it("keeps the unseen button from a press, and the message about allowed invites goes with the address", async () => {
    let me = { owner_id: "o", role: "member", email: "mai@acme.dev" };
    let stopped = true;
    const { services } = makeServices({
      "GET /api/v1/me": () => ({ body: me }),
      "GET /api/v1/account/invites-stopped": () => ({ body: stopped ? { email: "mai@acme.dev" } : {} }),
      "POST /api/v1/account/invites-allow": () => {
        stopped = false;
        return { body: {} };
      },
    });
    renderWith(<SigninSettings />, services);
    const allow = await screen.findByRole<HTMLButtonElement>("button", { name: "Allow again" });
    fireEvent.click(allow);
    expect(await screen.findByText("Invites to mai@acme.dev are allowed again")).toBeTruthy();
    // A key still on the button reaches nothing.
    expect(allow.disabled).toBe(true);
    // The email was changed in another tab: the message was about the old one.
    me = { ...me, email: "new@acme.dev" };
    fireEvent.focus(window);
    expect(await screen.findByText("new@acme.dev")).toBeTruthy();
    expect(screen.queryByText(/are allowed again/)).toBeNull();
  });

  it("has no line about invites when none are stopped or the server is older", async () => {
    for (const answer of [{ body: {} }, { status: 404, body: { error: { kind: "not_found", message: "no such route" } } }]) {
      const { services, f } = makeServices({
        "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "member", email: "mai@acme.dev" } }),
        "GET /api/v1/account/invites-stopped": () => answer,
        "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [] } }),
        "GET /api/v1/auth/log": () => ({ body: { entries: [] } }),
      });
      const view = renderWith(<SigninSettings />, services);
      expect(await screen.findByText("mai@acme.dev")).toBeTruthy();
      await waitFor(() => expect(f.of("GET", "/api/v1/account/invites-stopped")).toHaveLength(1));
      await act(async () => undefined);
      expect(screen.queryByText(/are stopped/)).toBeNull();
      expect(screen.queryByRole("alert")).toBeNull();
      view.unmount();
    }
  });

  it("drops the line about invites once the account's email is another one", async () => {
    let me = { owner_id: "o", role: "member", email: "old@acme.dev" };
    let answers = true;
    const { services } = makeServices({
      "GET /api/v1/me": () => ({ body: me }),
      "GET /api/v1/account/invites-stopped": () =>
        answers ? { body: { email: "old@acme.dev" } } : { status: 500, body: { error: { kind: "internal", message: "no answer" } } },
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [] } }),
    });
    renderWith(<SigninSettings />, services);
    expect(await screen.findByText("Invites to this address are stopped.")).toBeTruthy();
    // The new address's link was opened in another tab, and nothing says whether that address is stopped.
    me = { ...me, email: "new@acme.dev" };
    answers = false;
    fireEvent.focus(window);
    expect(await screen.findByText("new@acme.dev")).toBeTruthy();
    expect(screen.queryByText(/are stopped/)).toBeNull();
  });

  it("offers to add an email when the account has none", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [] } }) });
    renderWith(
      <AccountEmailPanel me={{ owner_id: "o", role: "owner", email: "", name: "", mode: "public" }} onChanged={() => undefined} />,
      services,
    );
    expect(screen.getByText("No email yet")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Add an email" }));
    expect(screen.getByRole("form", { name: "Add an email" })).toBeTruthy();
  });

  it("offers a fresh sign-in when the last one is too old to change the email", async () => {
    const go = vi.fn();
    const { services } = makeServices({
      "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "member", email: "old@acme.dev" } }),
      "POST /api/v1/auth/email-address": () => ({
        status: 403,
        body: { error: { kind: "forbidden", message: "this needs a sign-in from the last 10 minutes" } },
      }),
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    renderWith(
      <AccountEmailPanel
        me={{ owner_id: "o", role: "member", email: "old@acme.dev", name: "", mode: "public" }}
        onChanged={() => undefined}
        go={go}
      />,
      services,
    );
    fireEvent.click(screen.getByRole("button", { name: "Change email" }));
    fireEvent.change(screen.getByLabelText("New email"), { target: { value: "new@acme.dev" } });
    fireEvent.click(screen.getByRole("button", { name: "Send link" }));
    expect(await screen.findByText(/To change your email, sign in again first/)).toBeTruthy();
    expect(screen.queryByText(/This needs a sign-in/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Sign in again" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith(expect.stringMatching(/^\/signin\?return=/)));
  });

  it("leaves the server's sign-in methods to /admin, even for admins", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "admin" } }),
      "GET /api/v1/auth/settings": () => ({ body: settings }),
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [] } }),
    });
    renderWith(<SigninSettings />, services);
    expect(await screen.findByRole("button", { name: "Add a passkey" })).toBeTruthy();
    await waitFor(() => expect(f.of("GET", "/api/v1/me")).toHaveLength(1));
    expect(screen.queryByRole("heading", { name: "Sign-in" })).toBeNull();
    expect(f.of("GET", "/api/v1/auth/settings")).toHaveLength(0);
  });
});

describe("passkeys", () => {
  it("labels older passkeys and suggests replacing short recovery codes", async () => {
    const { services } = makeServices({
      "GET /api/v1/auth/passkeys": () => ({
        body: { old_recovery_codes: true, passkeys: [{ id: "p1", name: "Key", legacy: true, created_at: Date.now(), synced: false }] },
      }),
    });
    renderWith(<PasskeysPanel />, services);
    await screen.findByText("Key");
    expect(screen.queryByText(/May not ask for your PIN/)).toBeTruthy();
    expect(screen.queryByText(/Replace your shorter codes/)).toBeTruthy();
  });
  it("adds the first passkey and shows the recovery codes once", async () => {
    stubPasskeys({ id: "new" });
    let list: unknown[] = [];
    const { services, f } = makeServices({
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: list } }),
      "POST /api/v1/auth/passkeys/start": () => ({ body: { ceremony_id: "c", options: { challenge: "x" } } }),
      "POST /api/v1/auth/passkeys/finish": () => {
        list = [{ id: "p1", name: "Passkey", created_at: Date.now(), synced: true }];
        return { body: { passkey: list[0], recovery_codes: ["aaaaa-bbbbb", "ccccc-ddddd"] } };
      },
      "DELETE /api/v1/auth/passkeys/p1": () => ({ body: {} }),
    });
    renderWith(<PasskeysPanel />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Add a passkey" }));
    const dialog = await screen.findByRole("dialog", { name: "Your recovery codes" });
    expect(within(dialog).getByText("aaaaa-bbbbb")).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "I saved them" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(await screen.findByText(/Synced/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Remove Passkey" }));
    const confirm = screen.getByRole("dialog", { name: "Remove passkey “Passkey”?" });
    expect(f.of("DELETE", "/api/v1/auth/passkeys/p1")).toHaveLength(0);
    fireEvent.click(within(confirm).getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/auth/passkeys/p1")).toHaveLength(1));
  });

  it("shows a retryable error instead of an empty passkey list", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /api/v1/auth/passkeys": () =>
        fail ? { status: 500, body: { error: { kind: "internal", message: "passkeys down" } } } : { body: { passkeys: [] } },
    });
    renderWith(<PasskeysPanel />, services);
    expect(await screen.findByText("Passkeys down.")).toBeTruthy();
    expect(screen.queryByText(/None yet/)).toBeNull();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText(/None yet/)).toBeTruthy();
  });

  it("closes the recovery codes dialog with Escape and keeps focus inside", () => {
    const onClose = vi.fn();
    render(<RecoveryCodesDialog codes={["aaaaa-bbbbb"]} onClose={onClose} />);
    const dialog = screen.getByRole("dialog", { name: "Your recovery codes" });
    expect(dialog.getAttribute("aria-modal")).toBe("true");
    const saved = within(dialog).getByRole("button", { name: "I saved them" });
    saved.focus();
    fireEvent.keyDown(saved, { key: "Tab" });
    expect(dialog.contains(document.activeElement)).toBe(true);
    fireEvent.keyDown(dialog, { key: "Escape" });
    expect(onClose).toHaveBeenCalled();
  });

  it("says Copied for the recovery codes in a line that was there before", async () => {
    Object.defineProperty(navigator, "clipboard", { value: { writeText: async () => {} }, configurable: true });
    render(<RecoveryCodesDialog codes={["aaaaa-bbbbb"]} onClose={() => {}} />);
    const line = screen.getByRole("status");
    expect(line.textContent).toBe("");
    fireEvent.click(screen.getByRole("button", { name: "Copy" }));
    await waitFor(() => expect(line.textContent).toBe("Copied"));
    const again = async () => act(async () => void fireEvent.click(screen.getByRole("button", { name: "Copied" })));
    expect(await speaks(line, again)).toBe(true);
  });

  it("closes the company SSO dialog with Escape", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/settings": () => ({ body: settings }) });
    renderWith(<SigninMethodsPanel />, services);
    fireEvent.click(await screen.findByRole("button", { name: /Company SSO/ }));
    const dialog = screen.getByRole("dialog", { name: "Company SSO" });
    fireEvent.keyDown(dialog, { key: "Escape" });
    expect(screen.queryByRole("dialog", { name: "Company SSO" })).toBeNull();
  });

  it("puts Cancel, Test sign-in and Save in the company SSO dialog's button row", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/settings": () => ({ body: settings }) });
    renderWith(<SigninMethodsPanel />, services);
    fireEvent.click(await screen.findByRole("button", { name: /Company SSO/ }));
    const dialog = screen.getByRole("dialog", { name: "Company SSO" });
    const row = dialog.querySelector(".dlg-actions")!;
    expect([...row.querySelectorAll("button")].map((b) => [b.textContent, b.className])).toEqual([
      ["Cancel", "btn"],
      ["Test sign-in", "btn"],
      ["Save", "btn pri"],
    ]);
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog", { name: "Company SSO" })).toBeNull();
  });

  it("shows a retryable error instead of an empty signed-in devices list", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /api/v1/auth/devices": () =>
        fail ? { status: 500, body: { error: { kind: "internal", message: "devices down" } } } : { body: { devices: [] } },
    });
    renderWith(<DevicesPanel say={say} />, services);
    expect(await screen.findByText("Devices down.")).toBeTruthy();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.queryByText("Devices down.")).toBeNull());
  });

  it("offers longer recovery codes once per account, even without browser passkey support", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/me": () => ({ body: { owner_id: "short", mode: "public", needs_passkey: true } }),
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [], old_recovery_codes: true } }),
    });
    const first = renderWith(<PasskeyBanner />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/me")).toHaveLength(1));
    await act(async () => {});
    expect(screen.getByText(/shorter recovery codes/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Dismiss" }));
    expect(screen.queryByText(/shorter recovery codes/)).toBeNull();
    first.unmount();
    renderWith(<PasskeyBanner />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/me")).toHaveLength(2));
    await act(async () => {});
    expect(screen.queryByText(/shorter recovery codes/)).toBeNull();
  });

  it("does not repeat the recovery reminder after a visit to Settings", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/me": () => ({ body: { owner_id: "visits", mode: "public" } }),
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: [], old_recovery_codes: true } }),
    });
    renderWith(<PasskeyBanner />, services);
    expect(await screen.findByText(/shorter recovery codes/)).toBeTruthy();
    act(() => navigate("/settings"));
    act(() => navigate("/"));
    await act(async () => {});
    expect(screen.queryByText(/shorter recovery codes/)).toBeNull();
    expect(f.of("GET", "/api/v1/auth/passkeys")).toHaveLength(1);
  });

  it("asks for a passkey when the account has none, until Not now", async () => {
    stubPasskeys();
    const { services } = makeServices({ "GET /api/v1/me": () => ({ body: { owner_id: "later", needs_passkey: true } }) });
    const first = renderWith(<PasskeyBanner />, services);
    expect(await screen.findByRole("region", { name: "Add a passkey" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Not now" }));
    expect(screen.queryByRole("region", { name: "Add a passkey" })).toBeNull();
    first.unmount();
    // Another account on this browser is still asked.
    const other = makeServices({ "GET /api/v1/me": () => ({ body: { owner_id: "asked", needs_passkey: true } }) });
    renderWith(<PasskeyBanner />, other.services);
    expect(await screen.findByRole("region", { name: "Add a passkey" })).toBeTruthy();
  });

  it("asks for a passkey only on the library, where it covers nothing you read or write", async () => {
    stubPasskeys();
    const { services, f } = makeServices({ "GET /api/v1/me": () => ({ body: { owner_id: "reads", needs_passkey: true } }) });
    history.replaceState(null, "", "/a/t_1");
    renderWith(<PasskeyBanner />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/me")).toHaveLength(1));
    await act(async () => {});
    expect(screen.queryByRole("region", { name: "Add a passkey" })).toBeNull();
    act(() => navigate("/"));
    expect(screen.getByRole("region", { name: "Add a passkey" })).toBeTruthy();
    expect(document.activeElement).toBe(document.body);
  });

  it("lists a passkey added from the library's notice in a list that is open", async () => {
    stubPasskeys({ id: "new" });
    let list: unknown[] = [];
    const { services } = makeServices({
      "GET /api/v1/me": () => ({ body: { owner_id: "adds", needs_passkey: list.length === 0 } }),
      "GET /api/v1/auth/passkeys": () => ({ body: { passkeys: list } }),
      "POST /api/v1/auth/passkeys/start": () => ({ body: { ceremony_id: "c", options: { challenge: "x" } } }),
      "POST /api/v1/auth/passkeys/finish": () => {
        list = [{ id: "p1", name: "Passkey", created_at: Date.now(), synced: true }];
        return { body: { passkey: list[0] } };
      },
    });
    renderWith(
      <>
        <PasskeyBanner />
        <PasskeysPanel />
      </>,
      services,
    );
    await screen.findByText(/None yet/);
    const banner = await screen.findByRole("region", { name: "Add a passkey" });
    fireEvent.click(within(banner).getByRole("button", { name: "Add a passkey" }));
    expect(await screen.findByRole("button", { name: "Remove Passkey" })).toBeTruthy();
    expect(screen.queryByRole("region", { name: "Add a passkey" })).toBeNull();
  });

  it("does not ask in a browser that has no passkeys", async () => {
    vi.unstubAllGlobals();
    const { services, f } = makeServices({ "GET /api/v1/me": () => ({ body: { owner_id: "o", needs_passkey: true } }) });
    renderWith(<PasskeyBanner />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/me")).toHaveLength(1));
    await act(async () => {});
    expect(screen.queryByRole("region", { name: "Add a passkey" })).toBeNull();
  });
});

describe("signed-in devices and the security log", () => {
  const device = (id: string, name: string, current = false) => ({
    id,
    name,
    kind: "browser",
    where: "Hanoi",
    method: "passkey",
    created_at: 0,
    last_used_at: Date.now(),
    current,
  });

  it("signs out a device, and everywhere else", async () => {
    let devices = [device("d1", "This browser", true), device("d2", "Firefox on macOS")];
    const { services, f } = makeServices({
      "GET /api/v1/auth/devices": () => ({ body: { devices } }),
      "DELETE /api/v1/auth/devices/d2": () => ((devices = devices.slice(0, 1)), { body: {} }),
      "POST /api/v1/auth/devices/end-others": () => ({ body: {} }),
    });
    renderWith(<DevicesPanel say={say} />, services);
    expect(await screen.findByText("This browser")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Sign out everywhere else" }));
    expect(f.of("POST", "/api/v1/auth/devices/end-others")).toHaveLength(0);
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/auth/devices/end-others")).toHaveLength(1));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    fireEvent.click(screen.getByRole("button", { name: "Sign out Firefox on macOS" }));
    fireEvent.click(
      within(await screen.findByRole("dialog", { name: "Sign out Firefox on macOS?" })).getByRole("button", { name: "Sign out" }),
    );
    await waitFor(() => expect(say).toHaveBeenCalledWith("Signed out Firefox on macOS"));
    expect(say).toHaveBeenCalledWith("Signed out everywhere else");
  });

  it("opens the security log from Account", async () => {
    const { services } = makeServices({
      "GET /api/v1/auth/log": () => ({
        body: {
          entries: [
            { id: "1", at: Date.now(), kind: "token_reuse", device: "Pixel 9" },
            { id: "2", at: Date.now(), kind: "signin", method: "passkey", device: "This browser" },
          ],
        },
      }),
    });
    renderWith(<SecurityLog />, services);
    fireEvent.click(screen.getByRole("button", { name: /Security log/ }));
    const log = await screen.findByRole("dialog", { name: "Security log" });
    expect(await within(log).findByText("Sign-in used twice: the device was signed out")).toBeTruthy();
    expect(within(log).getByText("Signed in with a passkey")).toBeTruthy();
    fireEvent.keyDown(log, { key: "Escape" });
    expect(screen.queryByRole("dialog", { name: "Security log" })).toBeNull();
  });
});
