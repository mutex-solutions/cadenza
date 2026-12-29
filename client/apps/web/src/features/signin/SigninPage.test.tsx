import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { passkeyUsedPref, trustedDevicePref } from "../../app/prefs.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { EmailLinkPage } from "./EmailLinkPage.tsx";
import { SigninPage } from "./SigninPage.tsx";
import { words } from "../../app/unsentStore.ts";
import { HOME } from "../../app/unsentWords.ts";
import { VerifyEmailPage } from "./VerifyEmailPage.tsx";
import { rememberReturn, takeReturn } from "./returnPath.ts";
import { stubPasskeys } from "./webauthn.fake.ts";

const methods = { passkey: true, email_link: true, password: false, sso: { name: "Acme SSO" } };
const sent = { attempt: "att1", expires: 1, resend_in: 30 };

afterEach(() => {
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
  sessionStorage.clear();
});

describe("sign-in page", () => {
  it("leads with Connect this browser on a Local server opened from another computer", async () => {
    stubPasskeys();
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { passkey: true, email_link: false, password: false } }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "local" } }),
    });
    renderWith(<SigninPage onDone={() => {}} here={false} />, services);
    await screen.findByRole("button", { name: "Connect this browser" });
    const names = screen.getAllByRole("button").map((b) => b.textContent);
    expect(names.indexOf("Connect this browser")).toBeLessThan(names.indexOf("Continue with a passkey"));
    expect(screen.queryByText(/Ask your admin/)).toBeNull();
  });

  it("on the server's own computer offers the passkey and password, not a code", async () => {
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { passkey: true, email_link: false, password: true } }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "local" } }),
    });
    renderWith(<SigninPage onDone={() => {}} here />, services);
    expect(await screen.findByRole("button", { name: "Continue with a passkey" })).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: "Connect this browser" })).toBeNull());
  });

  it("leads with the emailed code on a Public server until this browser has used a passkey", async () => {
    const routes = {
      "GET /api/v1/auth/methods": () => ({ body: { passkey: true, email_link: true, password: false } }),
      "GET /api/v1/version": () => ({
        body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "public", signup: "open" },
      }),
    };
    const first = renderWith(<SigninPage onDone={() => {}} here={false} />, makeServices(routes).services);
    await screen.findByRole("button", { name: "Email me a sign-in code" });
    let names = screen.getAllByRole("button").map((b) => b.textContent);
    expect(names.indexOf("Email me a sign-in code")).toBeLessThan(names.indexOf("Continue with a passkey"));
    expect(screen.queryByText(/may not have an account here/)).toBeNull();
    first.unmount();

    passkeyUsedPref.set(true);
    renderWith(<SigninPage onDone={() => {}} here={false} />, makeServices(routes).services);
    await screen.findByRole("button", { name: "Email me a sign-in code" });
    names = screen.getAllByRole("button").map((b) => b.textContent);
    expect(names.indexOf("Continue with a passkey")).toBeLessThan(names.indexOf("Email me a sign-in code"));
    passkeyUsedPref.set(false);
  });

  it("says a CLI waits when the pair link opened the sign-in page", async () => {
    history.replaceState(null, "", "/machines?pair=KQ7-4XM&name=vm-03");
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: false } }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "local" } }),
    });
    renderWith(<SigninPage onDone={() => {}} here={false} />, services);
    expect(await screen.findByText(/A CLI is waiting for your approval. Connect this browser first/)).toBeTruthy();
  });

  it("connects a browser on the network with a code when the server has no sign-in methods (S-12)", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: false } }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "local" } }),
      "POST /api/v1/trusted-devices/requests": () => ({ body: { request_id: "d1", code: "482 193", secret: "s", expires: 0 } }),
      "POST /api/v1/trusted-devices/requests/d1/poll": () => ({ body: { status: "approved", token: "t", device_id: "dev1" } }),
    });
    const done = vi.fn();
    renderWith(<SigninPage onDone={done} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Connect this browser" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/trusted-devices/requests")[0]?.body).toMatchObject({ name: expect.any(String) });
    expect(trustedDevicePref.get()).toBe("dev1");
    trustedDevicePref.set("");
  });

  it("gives the whole command that approves it on the server, with and without Docker", async () => {
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: false } }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "local" } }),
      "POST /api/v1/trusted-devices/requests": () => ({ body: { request_id: "d1", code: "KQ7-4XM", secret: "s", expires: 0 } }),
      "POST /api/v1/trusted-devices/requests/d1/poll": () => ({ body: { status: "pending" } }),
      "POST /api/v1/trusted-devices/requests/d1/cancel": () => ({ body: {} }),
    });
    renderWith(<SigninPage onDone={() => {}} here={false} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Connect this browser" }));
    await screen.findByText(/as the account that runs it/);
    expect([...document.querySelectorAll(".cmd-line")].map((line) => line.textContent)).toEqual([
      "cadenza-server device approve KQ7-4XM",
      "docker compose exec cadenza /cadenza-server device approve KQ7-4XM",
    ]);
  });

  it("signs in with a code from a signed-in device in Public mode, as the same install each time", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "public" } }),
      "POST /api/v1/trusted-devices/requests": () => ({ body: { request_id: "d1", code: "KQ7-4XM", secret: "s", expires: 0 } }),
      "POST /api/v1/trusted-devices/requests/d1/poll": () => ({ body: { status: "approved", token: "t", device_id: "sd1" } }),
    });
    const done = vi.fn();
    const { unmount } = renderWith(<SigninPage onDone={done} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Use a code from a signed-in device" }));
    await waitFor(() => expect(done).toHaveBeenCalled());
    const asked = f.of("POST", "/api/v1/trusted-devices/requests")[0]!.body as { install_id: string; kind: string };
    expect(asked.kind).toBe("browser");
    expect(asked.install_id.length).toBeGreaterThanOrEqual(16);
    // Only Local mode remembers a trusted device: here the server's cookie is the sign-in.
    expect(trustedDevicePref.get()).toBe("");
    unmount();
    renderWith(<SigninPage onDone={done} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Use a code from a signed-in device" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/trusted-devices/requests")).toHaveLength(2));
    expect(f.of("POST", "/api/v1/trusted-devices/requests")[1]!.body).toEqual(asked);
  });

  it("says which account the browser joined, and signs out again if it isn't yours", async () => {
    let polls = 0;
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "public" } }),
      "POST /api/v1/trusted-devices/requests": () => ({ body: { request_id: "d1", code: "KQ7M-4XRT", secret: "s", expires: 0 } }),
      "POST /api/v1/trusted-devices/requests/d1/poll": () => {
        polls++;
        return { body: { status: "approved", token: "t", device_id: "sd1", account: "ana@example.com" } };
      },
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    const done = vi.fn();
    renderWith(<SigninPage onDone={done} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Use a code from a signed-in device" }));
    expect(await screen.findByText(/You're signed in as ana@example\.com\./)).toBeTruthy();
    expect(done).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Not you? Sign out" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(1));
    expect(await screen.findByRole("button", { name: "Use a code from a signed-in device" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Use a code from a signed-in device" }));
    fireEvent.click(await screen.findByRole("button", { name: "Continue" }));
    expect(done).toHaveBeenCalled();
    expect(polls).toBe(2);
  });

  it("tells the server when you back out, so the code can't be approved later", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "public" } }),
      "POST /api/v1/trusted-devices/requests": () => ({ body: { request_id: "d1", code: "KQ7-4XM", secret: "s", expires: 0 } }),
      "POST /api/v1/trusted-devices/requests/d1/poll": () => ({ body: { status: "pending" } }),
      "POST /api/v1/trusted-devices/requests/d1/cancel": () => ({ body: {} }),
    });
    const done = vi.fn();
    const { unmount } = renderWith(<SigninPage onDone={done} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Use a code from a signed-in device" }));
    const code = await screen.findByText("K Q 7, 4 X M");
    expect(code.closest("p")?.textContent).toBe("Code KQ7-4XMK Q 7, 4 X M");
    expect(screen.getByText(/signed in to your account/)).toBeTruthy();
    expect(screen.queryByText(/cadenza-server device approve/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/trusted-devices/requests/d1/cancel")[0]?.body).toEqual({ secret: "s" }));
    // Closing the page while it waits backs out the same way.
    fireEvent.click(await screen.findByRole("button", { name: "Use a code from a signed-in device" }));
    await screen.findByText("K Q 7, 4 X M");
    unmount();
    await waitFor(() => expect(f.of("POST", "/api/v1/trusted-devices/requests/d1/cancel")).toHaveLength(2));
    expect(done).not.toHaveBeenCalled();
  });

  it("says Sign in or create an account when sign-up is open, and asks everyone for the terms", async () => {
    const legal = { terms_url: "https://example.com/terms", terms_version: "2026-12" };
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, signup: "open", legal } }),
    });
    renderWith(<SigninPage onDone={() => {}} />, services);
    expect(await screen.findByRole("heading", { name: "Sign in or create an account" })).toBeTruthy();
    expect(await screen.findByRole("checkbox", { name: /terms of service/ })).toBeTruthy();
  });

  it("offers passkey first, then SSO, then the email link", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/methods": () => ({ body: methods }) });
    renderWith(<SigninPage onDone={() => {}} />, services);
    const buttons = await screen.findAllByRole("button");
    expect(buttons.map((b) => b.textContent)).toEqual([
      "Continue with a passkey",
      "Continue with Acme SSO",
      "Email me a sign-in code",
      "Use a recovery code",
      "Use a code from a signed-in device",
    ]);
    expect(screen.queryByLabelText("Password")).toBeNull();
  });

  it("signs in with a passkey through the device", async () => {
    const pk = stubPasskeys({ id: "cred-1" });
    const onDone = vi.fn();
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "POST /api/v1/auth/passkey/start": () => ({ body: { ceremony_id: "c1", options: { challenge: "abc" } } }),
      "POST /api/v1/auth/passkey/finish": () => ({ body: { token: "t", expires: 1 } }),
    });
    renderWith(<SigninPage onDone={onDone} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Continue with a passkey" }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(pk.parsed).toEqual([{ challenge: "abc" }]);
    expect(f.of("POST", "/api/v1/auth/passkey/finish")[0]!.body).toEqual({ ceremony_id: "c1", response: { id: "cred-1" } });
  });

  it("says in plain words that no passkey was used, not the browser's own text", async () => {
    const { get } = stubPasskeys();
    get.mockRejectedValueOnce(
      Object.assign(new Error("The operation either timed out or was not allowed. See: https://www.w3.org/TR/webauthn-2/"), {
        name: "NotAllowedError",
      }),
    );
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "POST /api/v1/auth/passkey/start": () => ({ body: { ceremony_id: "c1", options: {} } }),
    });
    renderWith(<SigninPage onDone={() => {}} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Continue with a passkey" }));
    expect(await screen.findByText(/No passkey was used\. .* Try again, or sign in another way\./)).toBeTruthy();
    expect(screen.queryByText(/w3\.org/)).toBeNull();
    // The status line sits by the button and is empty when there is nothing to say.
    expect(screen.getByRole("status").textContent).toBe("");
  });

  it("offers a server nobody has signed in to only what can work: no passkey, recovery code, device code or admin", async () => {
    stubPasskeys();
    const version = (owner_unclaimed: boolean) => () => ({
      body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "public", owner_unclaimed },
    });
    const all = { passkey: true, email_link: true, password: false };
    const { services } = makeServices({ "GET /api/v1/auth/methods": () => ({ body: all }), "GET /api/v1/version": version(true) });
    const first = renderWith(<SigninPage onDone={() => {}} />, services);
    await screen.findByRole("button", { name: "Email me a sign-in code" });
    await waitFor(() => expect(screen.queryByRole("button", { name: "Continue with a passkey" })).toBeNull());
    expect(screen.queryByRole("button", { name: "Use a recovery code" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Use a code from a signed-in device" })).toBeNull();
    expect(screen.queryByText(/Ask your admin/)).toBeNull();
    first.unmount();

    const owned = makeServices({ "GET /api/v1/auth/methods": () => ({ body: all }), "GET /api/v1/version": version(false) });
    renderWith(<SigninPage onDone={() => {}} />, owned.services);
    expect(await screen.findByRole("button", { name: "Continue with a passkey" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Use a recovery code" })).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Use a code from a signed-in device" })).toBeTruthy();
    expect(screen.getByText(/Ask your admin/)).toBeTruthy();
  });

  it("checks the address, then asks for the emailed code and signs in with it", async () => {
    const onDone = vi.fn();
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "POST /api/v1/auth/email": () => ({ body: sent }),
      "POST /api/v1/auth/email/code": () => ({ body: { token: "t", expires: 1 } }),
    });
    renderWith(<SigninPage onDone={onDone} />, services);
    const box = await screen.findByLabelText("Email");
    fireEvent.change(box, { target: { value: "nope" } });
    fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
    expect(await screen.findByText("Enter an email like you@acme.dev")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email")).toHaveLength(0);
    fireEvent.change(box, { target: { value: "you@acme.dev" } });
    fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
    expect(await screen.findByText("Enter the code we sent to you@acme.dev.")).toBeTruthy();
    const code = screen.getByLabelText("Code") as HTMLInputElement;
    expect(code.autocomplete).toBe("one-time-code");
    expect(code.inputMode).toBe("numeric");
    const signIn = screen.getByRole("button", { name: "Sign in" }) as HTMLButtonElement;
    fireEvent.change(code, { target: { value: "123 45" } });
    expect(signIn.disabled).toBe(false);
    fireEvent.click(signIn);
    expect(await screen.findByText("Enter the 6-digit code from the email.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email/code")).toHaveLength(0);
    fireEvent.change(code, { target: { value: "123 456" } });
    expect(code.value).toBe("123456");
    fireEvent.click(signIn);
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(f.of("POST", "/api/v1/auth/email/code")[0]!.body).toEqual({ attempt: "att1", code: "123456" });
  });

  it("asks for the terms before emailing a code while the owner is unclaimed, and sends the version accepted", async () => {
    const legal = { terms_url: "https://example.com/terms", terms_version: "2026-12" };
    const version = (owner_unclaimed: boolean) => () => ({
      body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, owner_unclaimed, legal },
    });
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "GET /api/v1/version": version(true),
      "POST /api/v1/auth/email": () => ({ body: sent }),
    });
    renderWith(<SigninPage onDone={() => {}} />, services);
    const terms = (await screen.findByRole("checkbox", { name: /terms of service/ })) as HTMLInputElement;
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "owner@example.com" } });
    const send = screen.getByRole("button", { name: "Email me a sign-in code" }) as HTMLButtonElement;
    fireEvent.click(send);
    expect(await screen.findByText("Accept the terms to set up this server.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email")).toHaveLength(0);
    fireEvent.click(terms);
    fireEvent.click(send);
    await screen.findByLabelText("Code");
    expect(f.of("POST", "/api/v1/auth/email")[0]!.body).toEqual({ email: "owner@example.com", accept_terms: "2026-12" });

    // Once the server has an owner, there is nothing to accept.
    const owned = makeServices({ "GET /api/v1/auth/methods": () => ({ body: methods }), "GET /api/v1/version": version(false) });
    renderWith(<SigninPage onDone={() => {}} />, owned.services);
    await waitFor(() => expect(owned.f.of("GET", "/api/v1/version").length).toBeGreaterThan(0));
    expect(screen.queryAllByRole("checkbox", { name: /terms of service/ })).toHaveLength(0);
  });

  it("waits for the human check when the server uses Turnstile, says so on the button, and sends its token once", async () => {
    let pass: (token: string) => void = () => {};
    let opts: Record<string, unknown> = {};
    const reset = vi.fn();
    vi.stubGlobal("turnstile", {
      render: (_el: HTMLElement, o: Record<string, unknown>) => {
        opts = o;
        pass = o.callback as (token: string) => void;
        return "w1";
      },
      reset,
      remove: vi.fn(),
    });
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, turnstile_site_key: "k" } }),
      "POST /api/v1/auth/email": () => ({ body: sent }),
    });
    renderWith(<SigninPage onDone={() => {}} />, services);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "you@acme.dev" } });
    const ask = screen.getByRole("button", { name: "Email me a sign-in code" }) as HTMLButtonElement;
    expect(ask.disabled).toBe(false);
    await waitFor(() => expect(opts.appearance).toBe("interaction-only"));
    expect(opts.size).toBe("flexible");
    expect(opts.theme).toBe("light");
    fireEvent.click(ask);
    expect(await screen.findByRole("button", { name: "Checking…" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email")).toHaveLength(0);
    act(() => pass("tok-1"));
    expect(await screen.findByText("Enter the code we sent to you@acme.dev.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email")[0]!.body).toEqual({ email: "you@acme.dev", turnstile: "tok-1" });
    expect(reset).toHaveBeenCalledWith("w1");
  });

  it("lets the button go after the check fails, and sends once Try again passes", async () => {
    let o: Record<string, unknown> = {};
    vi.stubGlobal("turnstile", {
      render: (_el: HTMLElement, opts: Record<string, unknown>) => {
        o = opts;
        return "w1";
      },
      reset: vi.fn(),
      remove: vi.fn(),
    });
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, turnstile_site_key: "k" } }),
      "POST /api/v1/auth/email": () => ({ body: sent }),
    });
    renderWith(<SigninPage onDone={() => {}} />, services);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "you@acme.dev" } });
    await waitFor(() => expect(o.callback).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
    expect(await screen.findByRole("button", { name: "Checking…" })).toBeTruthy();
    act(() => void (o["error-callback"] as () => void)());
    expect(await screen.findByRole("button", { name: "Email me a sign-in code" })).toBeTruthy();
    expect(screen.getAllByRole("alert").map((a) => a.textContent)).toEqual([expect.stringContaining("didn't finish")]);
    // Pressed again before Try again: it stops at once rather than waiting.
    fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
    await waitFor(() => expect(screen.queryByRole("button", { name: "Checking…" })).toBeNull());
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
    act(() => void (o.callback as (t: string) => void)("tok-9"));
    fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/auth/email")[0]?.body).toEqual({ email: "you@acme.dev", turnstile: "tok-9" }));
  });

  it("waits for a fresh check before Resend, but not before the code", async () => {
    let pass: ((token: string) => void) | undefined;
    vi.stubGlobal("turnstile", {
      render: (_el: HTMLElement, o: Record<string, unknown>) => {
        pass = o.callback as (token: string) => void;
        return "w1";
      },
      reset: vi.fn(),
      remove: vi.fn(),
    });
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "GET /api/v1/version": () => ({ body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, turnstile_site_key: "k" } }),
      "POST /api/v1/auth/email": () => ({ body: { ...sent, resend_in: 0 } }),
    });
    renderWith(<SigninPage onDone={() => {}} />, services);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "you@acme.dev" } });
    await waitFor(() => expect(pass).toBeDefined());
    act(() => pass!("tok-1"));
    fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
    const resend = (await screen.findByRole("button", { name: "Resend" })) as HTMLButtonElement;
    expect(resend.disabled).toBe(false);
    fireEvent.change(screen.getByLabelText("Code"), { target: { value: "123456" } });
    expect((screen.getByRole("button", { name: "Sign in" }) as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(resend);
    expect(await screen.findByRole("button", { name: "Checking…" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email")).toHaveLength(1);
    act(() => pass!("tok-2"));
    await waitFor(() => expect(f.of("POST", "/api/v1/auth/email")).toHaveLength(2));
    expect(f.of("POST", "/api/v1/auth/email")[1]!.body).toEqual({ email: "you@acme.dev", turnstile: "tok-2" });
  });

  it("offers Resend after its countdown, and another address", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      let n = 0;
      const { services, f } = makeServices({
        "GET /api/v1/auth/methods": () => ({ body: methods }),
        "POST /api/v1/auth/email": () => ({ body: { ...sent, attempt: `att${++n}`, resend_in: 2 } }),
      });
      renderWith(<SigninPage onDone={() => {}} />, services);
      fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "you@acme.dev" } });
      fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
      expect(await screen.findByText("Resend in 2s")).toBeTruthy();
      expect(screen.queryByRole("button", { name: /Resend/ })).toBeNull();
      await act(() => vi.advanceTimersByTimeAsync(2000));
      fireEvent.click(await screen.findByRole("button", { name: "Resend" }));
      expect(await screen.findByText("Resend in 2s")).toBeTruthy();
      expect(f.of("POST", "/api/v1/auth/email")).toHaveLength(2);
      fireEvent.click(screen.getByRole("button", { name: "Use a different email" }));
      expect(screen.getByLabelText("Email")).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("says why no code may come only where a new email can't get an account", async () => {
    const page = (signup: string) => ({
      "GET /api/v1/auth/methods": () => ({ body: { passkey: true, email_link: true, password: false } }),
      "GET /api/v1/version": () => ({
        body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "public", signup },
      }),
    });
    const invited = renderWith(<SigninPage onDone={() => {}} here={false} />, makeServices(page("invite")).services);
    expect(await screen.findByText(/^No code\? This email may not have an account here\./)).toBeTruthy();
    invited.unmount();
    renderWith(<SigninPage onDone={() => {}} here={false} />, makeServices(page("open")).services);
    await screen.findByRole("heading", { name: "Sign in or create an account" });
    expect(screen.queryByText(/may not have an account here/)).toBeNull();
  });

  it("says nothing about emailed codes when the server can't email, and says where to sign in when nothing else is offered", async () => {
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: false } }),
    });
    renderWith(<SigninPage onDone={() => {}} />, services);
    expect(await screen.findByRole("button", { name: "Connect this browser" })).toBeTruthy();
    expect(screen.queryByText(/may not have an account here/)).toBeNull();
  });

  it("goes to the provider for SSO, and SSO only hides the rest", async () => {
    const go = vi.fn();
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { ...methods, sso_only: true } }),
      "POST /api/v1/auth/sso/start": () => ({ body: { url: "https://id.acme.dev/auth?x" } }),
    });
    renderWith(<SigninPage onDone={() => {}} go={go} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Continue with Acme SSO" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("https://id.acme.dev/auth?x"));
    expect(f.of("POST", "/api/v1/auth/sso/start")[0]!.body).toEqual({ return: "/signin" });
    expect(screen.queryByRole("button", { name: "Continue with a passkey" })).toBeNull();
    expect(screen.queryByLabelText("Email")).toBeNull();
  });

  it("with SSO only, keeps the owner's own ways in behind Owner sign-in", async () => {
    const { get } = stubPasskeys();
    const onDone = vi.fn();
    const { services, f } = makeServices({
      // What the server answers with SSO only on: every other way is off for people who are not the owner.
      "GET /api/v1/auth/methods": () => ({
        body: { passkey: false, email_link: false, password: false, sso: { name: "Acme SSO" }, sso_only: true },
      }),
      "POST /api/v1/auth/email": () => ({ body: sent }),
      "POST /api/v1/auth/email/code": () => ({ body: { token: "t", expires: 1 } }),
      "POST /api/v1/auth/login": () => ({ body: { token: "t", expires: 1 } }),
      "POST /api/v1/auth/recovery": () => ({ body: { token: "t", expires: 1 } }),
      "POST /api/v1/auth/passkey/start": () => ({ body: { ceremony_id: "c1", options: {} } }),
      "POST /api/v1/auth/passkey/finish": () => ({ body: { token: "t", expires: 1 } }),
    });
    renderWith(<SigninPage onDone={onDone} />, services);
    await screen.findByRole("button", { name: "Continue with Acme SSO" });
    expect(screen.queryByLabelText("Email")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Owner sign-in" }));
    expect(screen.getByText("Only the owner of this server can sign in here. Everyone else uses Acme SSO.")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Continue with a passkey" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(get).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: "Sign in with a password" }));
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "correct horse" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(2));

    fireEvent.click(screen.getByRole("button", { name: "Use a recovery code" }));
    fireEvent.change(screen.getByLabelText("Recovery code"), { target: { value: "k3vq7-m2zxa" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the code" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(3));

    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "owner@acme.dev" } });
    fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
    fireEvent.change(await screen.findByLabelText("Code"), { target: { value: "123456" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(4));
    expect(f.of("POST", "/api/v1/auth/email/code")[0]!.body).toEqual({ attempt: "att1", code: "123456" });
  });

  it("has no Owner sign-in where the other ways are offered to everyone", async () => {
    const { services } = makeServices({ "GET /api/v1/auth/methods": () => ({ body: methods }) });
    renderWith(<SigninPage onDone={() => {}} />, services);
    await screen.findByRole("button", { name: "Continue with Acme SSO" });
    expect(screen.queryByRole("button", { name: "Owner sign-in" })).toBeNull();
  });

  it("keeps the app challenge across SSO so consent still appears", async () => {
    history.replaceState(null, "", "/signin?app_challenge=ch&app_redirect=cadenza%3A%2F%2Fsignin");
    const go = vi.fn();
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { ...methods, sso_only: true } }),
      "POST /api/v1/auth/sso/start": () => ({ body: { url: "https://id.acme.dev/auth?x" } }),
    });
    renderWith(<SigninPage onDone={() => {}} go={go} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Continue with Acme SSO" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("https://id.acme.dev/auth?x"));
    expect(f.of("POST", "/api/v1/auth/sso/start")[0]!.body).toEqual({
      return: "/signin?app_challenge=ch&app_redirect=cadenza%3A%2F%2Fsignin",
    });
  });

  it("returns to a safe return path after signing in, including through SSO", async () => {
    history.replaceState(null, "", "/signin?return=%2Faccount%2Fverify-email");
    const go = vi.fn();
    const onDone = vi.fn();
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { ...methods, password: true } }),
      "POST /api/v1/auth/login": () => ({ body: { token: "t" } }),
      "POST /api/v1/auth/sso/start": () => ({ body: { url: "https://id.acme.dev/auth?x" } }),
    });
    const { unmount } = renderWith(<SigninPage onDone={onDone} go={go} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign in with a password" }));
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "correct horse" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("/account/verify-email"));
    expect(onDone).not.toHaveBeenCalled();
    unmount();
    go.mockClear();
    renderWith(<SigninPage onDone={onDone} go={go} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Continue with Acme SSO" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("https://id.acme.dev/auth?x"));
    expect(f.of("POST", "/api/v1/auth/sso/start")[0]!.body).toEqual({ return: "/account/verify-email" });
  });

  it.each([
    "/%5Cevil.example",
    "/%09/evil.example",
    "/%0A/evil.example",
    "/%7F/evil.example",
    "/.//evil.example",
    "/a/..//evil.example",
    "/%2e//evil.example",
    "/%2e%2e//evil.example",
  ])("refuses an unsafe return path %s", async (ret) => {
    history.replaceState(null, "", "/signin?return=" + ret);
    const go = vi.fn();
    const onDone = vi.fn();
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { ...methods, password: true } }),
      "POST /api/v1/auth/login": () => ({ body: { token: "t" } }),
    });
    const { unmount } = renderWith(<SigninPage onDone={onDone} go={go} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign in with a password" }));
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "correct horse" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(go).not.toHaveBeenCalled();
    unmount();
  });

  it("shows the reason an SSO sign-in failed", async () => {
    history.replaceState(null, "", "/signin?error=sso_may_not_join");
    const { services } = makeServices({ "GET /api/v1/auth/methods": () => ({ body: methods }) });
    renderWith(<SigninPage onDone={() => {}} />, services);
    expect(await screen.findByText("Your company account can't join here. Ask your admin.")).toBeTruthy();
  });

  it("never shows the words of a link", async () => {
    history.replaceState(null, "", "/signin?error=Call+555+0100+to+unlock+your+account");
    const { services } = makeServices({ "GET /api/v1/auth/methods": () => ({ body: methods }) });
    renderWith(<SigninPage onDone={() => {}} />, services);
    expect((await screen.findByRole("alert")).textContent).toBe("Something went wrong while signing in. Try again.");
    expect(screen.queryByText(/555 0100/)).toBeNull();
  });

  it("asks before handing a fresh sign-in to the app that opened it", async () => {
    history.replaceState(null, "", "/signin?app_challenge=ch&app_redirect=cadenza%3A%2F%2Fsignin");
    const go = vi.fn();
    const onDone = vi.fn();
    const { services, f } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: { ...methods, password: true } }),
      "POST /api/v1/auth/login": () => ({ body: { token: "t" } }),
      "POST /api/v1/auth/app/code": () => ({ body: { url: "cadenza://signin?code=k" } }),
    });
    renderWith(<SigninPage onDone={onDone} go={go} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign in with a password" }));
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "correct horse" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    expect(await screen.findByRole("heading", { name: "Sign in the app?" })).toBeTruthy();
    expect(screen.getByText(location.host)).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/app/code")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Sign in the app" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("cadenza://signin?code=k"));
    expect(f.of("POST", "/api/v1/auth/app/code")[0]!.body).toEqual({ challenge: "ch", redirect: "cadenza://signin" });
    expect(onDone).not.toHaveBeenCalled();
  });

  it("signs in with a recovery code", async () => {
    const onDone = vi.fn();
    const { services } = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "POST /api/v1/auth/recovery": () => ({ body: { token: "t", needs_passkey: true } }),
    });
    renderWith(<SigninPage onDone={onDone} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Use a recovery code" }));
    fireEvent.change(screen.getByLabelText("Recovery code"), { target: { value: "k3vq7-m2zxa" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the code" }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
  });
});

describe("email link page", () => {
  it("uses the token from the fragment once and drops it from the address", async () => {
    history.replaceState(null, "", "/signin/email#token=tok1");
    const onDone = vi.fn();
    const { services, f } = makeServices({ "POST /api/v1/auth/email/finish": () => ({ body: { token: "t" } }) });
    renderWith(<EmailLinkPage onDone={onDone} />, services);
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(f.of("POST", "/api/v1/auth/email/finish")[0]!.body).toEqual({ token: "tok1" });
    expect(location.hash).toBe("");
  });

  it("explains a link that doesn't work", async () => {
    history.replaceState(null, "", "/signin/email#token=old");
    const { services } = makeServices({
      "POST /api/v1/auth/email/finish": () => ({
        status: 401,
        body: { error: { kind: "unauthorized", message: "this sign-in was started in another browser" } },
      }),
    });
    renderWith(<EmailLinkPage onDone={() => {}} />, services);
    expect(await screen.findByText("This sign-in was started in another browser.")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Back to sign in" })).toBeTruthy();
  });

  it("carries a return path from the email request through the emailed link", async () => {
    history.replaceState(null, "", "/signin?return=%2Faccount%2Fverify-email");
    const first = makeServices({
      "GET /api/v1/auth/methods": () => ({ body: methods }),
      "POST /api/v1/auth/email": () => ({ body: sent }),
    });
    const { unmount } = renderWith(<SigninPage onDone={() => {}} />, first.services);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "you@acme.dev" } });
    fireEvent.click(screen.getByRole("button", { name: "Email me a sign-in code" }));
    await screen.findByText("Enter the code we sent to you@acme.dev.");
    unmount();

    history.replaceState(null, "", "/signin/email#token=tok1");
    const go = vi.fn();
    const onDone = vi.fn();
    const second = makeServices({ "POST /api/v1/auth/email/finish": () => ({ body: { token: "t" } }) });
    renderWith(<EmailLinkPage onDone={onDone} go={go} />, second.services);
    await waitFor(() => expect(go).toHaveBeenCalledWith("/account/verify-email"));
    expect(onDone).not.toHaveBeenCalled();
  });

  it("offers to request a new link when an invite link opens in another browser", async () => {
    history.replaceState(null, "", "/signin/email#token=old&invite=cz_in_abc");
    const { services } = makeServices({
      "POST /api/v1/auth/email/finish": () => ({
        status: 401,
        body: { error: { kind: "unauthorized", message: "this sign-in was started in another browser" } },
      }),
    });
    renderWith(<EmailLinkPage onDone={() => {}} />, services);
    expect(await screen.findByText("This sign-in was started in another browser.")).toBeTruthy();
    const link = screen.getByRole("link", { name: "Request a new link" });
    expect(link.getAttribute("href")).toBe("/invite/cz_in_abc");
  });
});

describe("email verification page", () => {
  it("uses the token from the fragment once and drops it from the address", async () => {
    history.replaceState(null, "", "/account/verify-email#token=tok1");
    const { services, f } = makeServices({ "POST /api/v1/auth/email/verify": () => ({ body: {} }) });
    renderWith(<VerifyEmailPage />, services);
    expect(await screen.findByRole("heading", { name: "Email verified" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email/verify")[0]!.body).toEqual({ token: "tok1" });
    expect(location.hash).toBe("");
    expect(screen.getByRole("link", { name: "Open Cadenza" })).toBeTruthy();
  });

  it("explains a verification link that doesn't work", async () => {
    history.replaceState(null, "", "/account/verify-email#token=old");
    const { services } = makeServices({
      "POST /api/v1/auth/email/verify": () => ({
        status: 401,
        body: { error: { kind: "unauthorized", message: "this verification link expired" } },
      }),
    });
    renderWith(<VerifyEmailPage />, services);
    expect(await screen.findByText("This verification link expired.")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Back to Cadenza" })).toBeTruthy();
  });

  it("asks a signed-out browser to sign in to the account being verified, keeping the token and return path", async () => {
    history.replaceState(null, "", "/account/verify-email#token=tok1");
    const { services } = makeServices({
      "POST /api/v1/auth/email/verify": () => ({
        status: 401,
        body: { error: { kind: "unauthorized", message: "no credentials", fix: "sign in" } },
      }),
      "GET /api/v1/me": () => ({
        status: 401,
        body: { error: { kind: "unauthorized", message: "whatever the server says" } },
      }),
    });
    renderWith(<VerifyEmailPage />, services);
    expect(await screen.findByRole("heading", { name: "Sign in to verify your email" })).toBeTruthy();
    expect(screen.getByText(/open the link in the browser where you're signed in/i)).toBeTruthy();
    expect(screen.getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe("/signin?return=%2Faccount%2Fverify-email");
    expect(sessionStorage.getItem("cadenza.verifyEmailToken")).toBe("tok1");
    expect(screen.queryByText("No credentials.")).toBeNull();
  });

  it("uses a token kept in sessionStorage after returning from sign-in, once", async () => {
    sessionStorage.setItem("cadenza.verifyEmailToken", "tok9");
    history.replaceState(null, "", "/account/verify-email");
    const { services, f } = makeServices({ "POST /api/v1/auth/email/verify": () => ({ body: {} }) });
    renderWith(<VerifyEmailPage />, services);
    expect(await screen.findByRole("heading", { name: "Email verified" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email/verify")[0]!.body).toEqual({ token: "tok9" });
    expect(sessionStorage.getItem("cadenza.verifyEmailToken")).toBeNull();
  });

  it("clears the token on a wrong-account 403 and offers sign out and continue", async () => {
    history.replaceState(null, "", "/account/verify-email#token=tok1");
    const go = vi.fn();
    const { services, f } = makeServices({
      "POST /api/v1/auth/email/verify": () => ({
        status: 403,
        body: { error: { kind: "forbidden", message: "this verification link is for another account" } },
      }),
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    renderWith(<VerifyEmailPage go={go} />, services);
    expect(await screen.findByText("This verification link is for another account.")).toBeTruthy();
    expect(sessionStorage.getItem("cadenza.verifyEmailToken")).toBeNull();
    words.keep(HOME, "answer", "q1", JSON.stringify({ note: "not sent" }));
    fireEvent.click(screen.getByRole("button", { name: "Sign out and continue" }));
    expect(screen.getByText(/^Not sent yet: 1 answer\./)).toBeTruthy();
    expect(words.read(HOME, "answer", "q1")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Delete and sign out" }));
    expect(words.read(HOME, "answer", "q1")).toBeNull();
    await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Faccount%2Fverify-email"));
    expect(sessionStorage.getItem("cadenza.verifyEmailToken")).toBe("tok1");
    expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(1);
  });
});

describe("remembered return paths", () => {
  it.each(["/.//evil.example", "/a/..//evil.example", "/%2e//evil.example", "/%2e%2e//evil.example"])(
    "ignores a normalized protocol-relative path %s",
    (p) => {
      rememberReturn(p);
      expect(takeReturn()).toBeUndefined();
    },
  );

  it("consumes a fresh path and ignores one older than fifteen minutes", () => {
    vi.useFakeTimers();
    try {
      vi.setSystemTime(1_000_000);
      rememberReturn("/account/verify-email");
      expect(takeReturn(1_000_000 + 14 * 60_000)).toBe("/account/verify-email");
      expect(takeReturn(1_000_000 + 14 * 60_000)).toBeUndefined();
      rememberReturn("/account/verify-email");
      expect(takeReturn(1_000_000 + 16 * 60_000)).toBeUndefined();
    } finally {
      vi.useRealTimers();
    }
  });
});

it("joins by link only after confirming a name", async () => {
  stubPasskeys();
  history.replaceState(null, "", "/signin/email#token=cz_join_link");
  const onDone = vi.fn();
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { mode: "public" } }),
    "POST /api/v1/invite-links/join": (c) => {
      expect(c.body).toEqual({ token: "cz_join_link", name: "Bo" });
      return { body: { needs_passkey: true } };
    },
  });
  renderWith(<EmailLinkPage onDone={onDone} />, services);
  expect.soft(screen.queryByText("Loading…")).toBeTruthy();
  fireEvent.change(await screen.findByLabelText("Your name"), { target: { value: "Bo" } });
  expect(screen.queryByText("Loading…")).toBeNull();
  expect(screen.getByText(/Save .*recovery codes/).classList.contains("auth-lede")).toBe(true);
  expect(location.hash).toBe("");
  expect(onDone).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Join as a member" }));
  await waitFor(() => expect(onDone).toHaveBeenCalledOnce());
});

it("requires the server’s terms before joining by link", async () => {
  stubPasskeys();
  history.replaceState(null, "", "/signin/email#token=cz_join_terms");
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { legal: { terms_version: "v1", terms_url: "https://example.org/terms" } } }),
    "POST /api/v1/invite-links/join": (c) => {
      expect(c.body).toEqual({ token: "cz_join_terms", name: "Bo", accept_terms: "v1" });
      return { body: { needs_passkey: true } };
    },
  });
  const done = vi.fn();
  renderWith(<EmailLinkPage onDone={done} />, services);
  fireEvent.change(await screen.findByLabelText("Your name"), { target: { value: "Bo" } });
  const terms = await screen.findByRole("checkbox");
  const submit = screen.getByRole("button", { name: "Join as a member" }) as HTMLButtonElement;
  expect(submit.disabled).toBe(true);
  fireEvent.click(terms);
  fireEvent.click(submit);
  await waitFor(() => expect(done).toHaveBeenCalledOnce());
});

it.each([true, false])("shows one-use codes before leaving a link signup (passkey support: %s)", async (passkeys) => {
  if (passkeys) stubPasskeys();
  else vi.stubGlobal("PublicKeyCredential", undefined);
  history.replaceState(null, "", "/signin/email#token=cz_join_home");
  const done = vi.fn();
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { mode: "public" } }),
    "POST /api/v1/invite-links/join": (c) => {
      expect(c.body).toEqual({ token: "cz_join_home", name: "Bo", no_passkey: passkeys ? undefined : true });
      return { body: { recovery_codes: ["one-use"] } };
    },
  });
  renderWith(<EmailLinkPage onDone={done} />, services);
  fireEvent.change(await screen.findByLabelText("Your name"), { target: { value: "Bo" } });
  fireEvent.click(screen.getByRole("button", { name: "Join as a member" }));
  expect(await screen.findByText("one-use")).toBeTruthy();
  expect(screen.getByText(/first passkey replaces these codes/i)).toBeTruthy();
  expect(done).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "I saved them" }));
  expect(done).toHaveBeenCalledOnce();
});

it("can resume a link signup when the server comes back before a name was entered", async () => {
  history.replaceState(null, "", "/signin/email#token=cz_join_example");
  let online = false;
  const { services, f } = makeServices({
    "GET /api/v1/version": () => {
      if (!online) throw new TypeError("Failed to fetch");
      return { body: { mode: "public" } };
    },
  });
  renderWith(<EmailLinkPage onDone={vi.fn()} />, services);
  await screen.findByRole("alert");
  expect(location.hash).toBe("");
  online = true;
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByLabelText("Your name")).toBeTruthy();
  expect(location.hash).toBe("");
  expect(f.of("POST", "/api/v1/invite-links/join")).toHaveLength(0);
});
