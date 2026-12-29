import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { EmailLinkPage } from "./EmailLinkPage.tsx";
import { stubPasskeys } from "./webauthn.fake.ts";

afterEach(() => {
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
  sessionStorage.clear();
});

it("explains a closed invite link before asking for a name", async () => {
  history.replaceState(null, "", "/signin/email#token=cz_join_closed");
  const { services, f } = makeServices({
    "GET /api/v1/version": () => ({ body: { mode: "public", features: ["invite-link-check"] } }),
    "POST /api/v1/invite-links/check": (c) => {
      expect(c.body).toEqual({ token: "cz_join_closed" });
      return { status: 404, body: { error: { kind: "not_found", message: "this invite link is no longer valid" } } };
    },
  });
  renderWith(<EmailLinkPage onDone={vi.fn()} />, services);
  await waitFor(() => expect(screen.queryByText("Loading…")).toBeNull());
  expect(screen.queryByLabelText("Your name")).toBeNull();
  expect(screen.getByRole("alert").textContent).toMatch(/this invite link is no longer valid/i);
  expect(screen.getByRole("link", { name: "Back to sign in" }).getAttribute("href")).toBe("/signin");
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
  expect(f.of("POST", "/api/v1/invite-links/join")).toHaveLength(0);
});

it("offers sign-in when the last place goes before joining", async () => {
  history.replaceState(null, "", "/signin/email#token=cz_join_last");
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { mode: "public" } }),
    "POST /api/v1/invite-links/join": () => ({
      status: 404,
      body: { error: { kind: "not_found", message: "this invite link is no longer valid" } },
    }),
  });
  renderWith(<EmailLinkPage onDone={vi.fn()} />, services);
  fireEvent.change(await screen.findByLabelText("Your name"), { target: { value: "Bo" } });
  fireEvent.click(screen.getByRole("button", { name: "Join as a member" }));
  expect((await screen.findByRole("alert")).textContent).toMatch(/no longer valid/i);
  expect(screen.getByRole("link", { name: "Back to sign in" }).getAttribute("href")).toBe("/signin");
});

it("joins by link only after confirming a name", async () => {
  stubPasskeys();
  history.replaceState(null, "", "/signin/email#token=cz_join_link");
  const onDone = vi.fn();
  const { services } = makeServices({
    "GET /api/v1/version": () => ({ body: { mode: "public", features: ["invite-link-check"] } }),
    "POST /api/v1/invite-links/check": () => ({ body: {} }),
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
