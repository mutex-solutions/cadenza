import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { EmailLinkPage } from "./EmailLinkPage.tsx";
import { SigninPage } from "./SigninPage.tsx";

const methods = { passkey: true, email_link: true, password: false, sso: { name: "Acme SSO" } };
const sent = { attempt: "att1", expires: 1, resend_in: 30 };

afterEach(() => {
  history.replaceState(null, "", "/");
  sessionStorage.clear();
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
    // Whoever made their account with it already only needs to sign in.
    expect(screen.getByRole("link", { name: "Back to sign in" }).getAttribute("href")).toBe("/signin");
  });

  it.each([
    [
      "names no code when the link came from an invite, whose email has none",
      "&invite=cz_in_abc",
      /^Open it .* asked, or request a new link\.$/,
    ],
    ["names the code when the email has one", "", /or type the code there/],
  ])("%s", async (_, invite, fix) => {
    history.replaceState(null, "", `/signin/email#token=old${invite}`);
    const error = {
      kind: "unauthorized",
      message: "this link doesn't work here: it was already used or asked for in another browser",
      fix: "open it in the browser where you asked, or type the code there",
    };
    const { services } = makeServices({ "POST /api/v1/auth/email/finish": () => ({ status: 401, body: { error } }) });
    renderWith(<EmailLinkPage onDone={() => {}} />, services);
    expect(await screen.findByText(fix)).toBeTruthy();
    expect(screen.queryByText(/type the code/) === null).toBe(!!invite);
    expect(screen.getByText(/asked for in another browser/)).toBeTruthy();
  });

  it.each([
    [
      "keeps other advice of the server",
      403,
      { kind: "forbidden", message: "this server does not allow signing in this way", fix: "use the sign-in your admin set up" },
      "Use the sign-in your admin set up.",
    ],
    [
      "adds no advice where the server gave none",
      401,
      { kind: "unauthorized", message: "this sign-in was started in another browser" },
      "This sign-in was started in another browser.",
    ],
  ])("%s, for a link from an invite", async (_, status, error, says) => {
    history.replaceState(null, "", "/signin/email#token=old&invite=cz_in_abc");
    const { services } = makeServices({ "POST /api/v1/auth/email/finish": () => ({ status, body: { error } }) });
    renderWith(<EmailLinkPage onDone={() => {}} />, services);
    expect(await screen.findByText(says)).toBeTruthy();
    expect(screen.queryByText(/request a new link\./)).toBeNull();
    expect(screen.getByRole("link", { name: "Request a new link" })).toBeTruthy();
  });
});
