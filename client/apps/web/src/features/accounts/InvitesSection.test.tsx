import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import * as clipboard from "../../app/clipboard.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { InvitesSection } from "./InvitesSection.tsx";

const pending = {
  id: "iv_1",
  email: "bo@acme.dev",
  role: "admin",
  invited_by: "Long",
  created_at: Date.now() - 60_000,
  expires_at: Date.now(),
};

function setup(emailed: boolean) {
  let invites = [pending];
  return makeServices({
    "GET /api/v1/invites": () => ({ body: { invites } }),
    "POST /api/v1/invites": (c) => {
      const b = c.body as { email: string; role: string };
      invites = [{ ...pending, id: "iv_2", email: b.email, role: b.role }];
      return { body: { ...pending, id: "iv_2", email: b.email, role: b.role, link: "https://cadenza.test/invite/cz_inv_x", emailed } };
    },
    "DELETE /api/v1/invites/iv_1": () => {
      invites = [];
      return { body: {} };
    },
  });
}

const settings = { passkey: true, email_link: true, password: false, mail_ready: true };
const withSettings = (s: object) =>
  makeServices({
    "GET /api/v1/invites": () => ({ body: { invites: [] } }),
    "GET /api/v1/auth/settings": () => ({ body: { ...settings, ...s } }),
  }).services;

describe("Admin → Invites", () => {
  it("says which settings email needs, and where, instead of a form that can't work", async () => {
    renderWith(<InvitesSection owner />, withSettings({ mail_ready: false }));
    const lines = (await screen.findByText(/CADENZA_SMTP_URL=/)).parentElement!;
    expect(screen.getByRole("heading", { name: "Invite by email" })).toBeTruthy();
    expect(screen.queryByText(/Invites need email/)).toBeNull();
    expect(lines.textContent).toContain("CADENZA_SMTP_FROM='Cadenza <cadenza@example.com>'");
    expect(screen.getByText("~/.config/cadenza-server/env")).toBeTruthy();
    expect(screen.getByText("compose.override.yml")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Create invite link" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
  });

  it.each([
    ["Email code is off", { email_link: false }, "Email code is off. Turn it on under Sign-up and sign-in"],
    ["only company SSO signs in", { sso: { on: true, only: true } }, "open Company SSO and turn SSO only off. Then"],
    [
      "only company SSO signs in and Email code is off",
      { email_link: false, sso: { on: true, only: true } },
      "open Company SSO and turn SSO only off, then turn Email code on. Then",
    ],
  ])("says what to change in the sign-in methods when %s", async (_, s, how) => {
    renderWith(<InvitesSection owner />, withSettings(s));
    const link = await screen.findByRole("link", { name: "Sign-up and sign-in" });
    expect(link.getAttribute("href")).toBe("/admin/signin");
    expect(link.closest("p")?.textContent).toContain(how);
    if ("sso" in s) expect(link.closest("p")?.textContent).toContain("Everyone but the owner signs in through company SSO.");
    expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
  });

  it("shows no form before it knows that invites work, and the form when that can't be read", async () => {
    let fail: (e: Error) => void = () => undefined;
    const services = withSettings({});
    const call = services.client.call.bind(services.client);
    services.client.call = ((name: string, ...rest: []) =>
      name === "signin-settings"
        ? new Promise((_, reject) => (fail = reject))
        : (call as (...a: unknown[]) => unknown)(name, ...rest)) as typeof services.client.call;
    renderWith(<InvitesSection owner />, services);
    expect(await screen.findByText(/No pending invites/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Invite" })).toBeNull();
    act(() => fail(new Error("an older server")));
    expect(await screen.findByRole("button", { name: "Invite" })).toBeTruthy();
  });

  it.each([
    ["email is not set up", { mail_ready: false }],
    ["Email code is off", { email_link: false }],
  ])("offers Revoke but not Resend, which would end the old invite first, when %s", async (_, s) => {
    const { services, f } = makeServices({
      "GET /api/v1/invites": () => ({ body: { invites: [pending] } }),
      "GET /api/v1/auth/settings": () => ({ body: { ...settings, ...s } }),
    });
    renderWith(<InvitesSection owner />, services);
    expect(await screen.findByRole("button", { name: "Revoke the invite to bo@acme.dev" })).toBeTruthy();
    await screen.findByText(/CADENZA_SMTP_URL=|Email code is off/);
    expect(screen.queryByRole("button", { name: "Resend the invite to bo@acme.dev" })).toBeNull();
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(0);
  });

  it("shows a local error for an invalid email without sending", async () => {
    const { services, f } = setup(false);
    renderWith(<InvitesSection owner />, services);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "mai@" } });
    fireEvent.click(screen.getByRole("button", { name: "Invite" }));
    expect(f.of("POST", "/api/v1/invites")).toHaveLength(0);
    expect(screen.getByRole("alert").textContent).toMatch(/email address/);
  });

  it("explains that a copied link still needs email sign-in after a delivery failure", async () => {
    const { services, f } = setup(false);
    renderWith(<InvitesSection owner />, services);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "mai@acme.dev" } });
    fireEvent.change(screen.getByLabelText("Role"), { target: { value: "admin" } });
    fireEvent.click(screen.getByRole("button", { name: "Invite" }));
    const failed = (await screen.findByText(/The invite email to mai@acme.dev as Admin failed/)).textContent;
    expect(failed).toContain("Joining still requires a sign-in email");
    expect(f.of("POST", "/api/v1/invites")[0]?.body).toEqual({ email: "mai@acme.dev", role: "admin" });
  });

  it("keeps the replacement link available when delivery fails", async () => {
    const { services } = setup(false);
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByText("https://cadenza.test/invite/cz_inv_x")).toBeTruthy();
  });

  it("revokes before resending on an older server: a failed replacement says the old link is gone, and leaves no two live links", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/invites": () => ({ body: { invites: [pending] } }),
      "DELETE /api/v1/invites/iv_1": () => ({ body: {} }),
      "POST /api/v1/invites": () => ({ status: 409, body: { error: { kind: "conflict", message: "daily limit" } } }),
    });
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/revoked, but a new one couldn't be made/);
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(1);
  });

  const resends = { "GET /api/v1/version": () => ({ body: { features: ["invite-resend"] } }) };

  it("leaves the old invite alone when the server refuses the new one, and says why", async () => {
    const { services, f } = makeServices({
      ...resends,
      "GET /api/v1/invites": () => ({ body: { invites: [pending] } }),
      "DELETE /api/v1/invites/iv_1": () => ({ body: {} }),
      "POST /api/v1/invites": () => ({
        status: 403,
        body: { error: { kind: "forbidden", message: "you sent 20 invites today, the most for one day", fix: "try again tomorrow" } },
      }),
    });
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(
      /^You sent 20 invites today, the most for one day\.\s?Try again tomorrow\.$/,
    );
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(0);
    expect(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" })).toBeTruthy();
  });

  it("resends in one call where the server ends the old invite itself", async () => {
    const { services, f } = makeServices({
      ...resends,
      "GET /api/v1/invites": () => ({ body: { invites: [pending] } }),
      "POST /api/v1/invites": () => ({ body: { ...pending, id: "iv_2", link: "https://cadenza.test/invite/cz_inv_x", emailed: false } }),
    });
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByText("https://cadenza.test/invite/cz_inv_x")).toBeTruthy();
    expect(f.of("POST", "/api/v1/invites").map((c) => c.body)).toEqual([{ email: "bo@acme.dev", role: "admin", resends: "iv_1" }]);
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(0);
  });

  it("changes nothing while the server can't say whether it resends in one step", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/version": () => {
        throw new TypeError("Failed to fetch");
      },
      "GET /api/v1/invites": () => ({ body: { invites: [pending] } }),
      "DELETE /api/v1/invites/iv_1": () => ({ body: {} }),
    });
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(0);
    expect(f.of("POST", "/api/v1/invites")).toHaveLength(0);
  });

  it("makes no new invite when the old one was already accepted or revoked", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/invites": () => ({ body: { invites: [pending] } }),
      "DELETE /api/v1/invites/iv_1": () => ({ status: 404, body: { error: { kind: "not_found", message: "no open invite" } } }),
    });
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(f.of("POST", "/api/v1/invites")).toHaveLength(0);
  });

  it("offers an admin who isn't the owner neither the Admin role nor an admin's invite", async () => {
    const { services } = setup(true);
    renderWith(<InvitesSection />, services);
    expect(await screen.findByText("bo@acme.dev")).toBeTruthy();
    expect(screen.queryByLabelText("Role")).toBeNull();
    expect(screen.queryByRole("button", { name: "Resend the invite to bo@acme.dev" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Revoke the invite to bo@acme.dev" })).toBeNull();
  });

  it("says that an invite whose sender is no admin any more ended, and still offers to resend or revoke it", async () => {
    const { services } = makeServices({
      "GET /api/v1/invites": () => ({ body: { invites: [{ ...pending, ended: true }] } }),
      "GET /api/v1/auth/settings": () => ({ body: settings }),
    });
    renderWith(<InvitesSection owner />, services);
    const row = (await screen.findByText("bo@acme.dev")).closest("li")!;
    expect(row.textContent).toContain("Ended");
    expect(row.textContent).not.toContain("expires");
    expect(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Revoke the invite to bo@acme.dev" })).toBeTruthy();
  });

  it("revokes a pending invite", async () => {
    const { services, f } = setup(true);
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Revoke the invite to bo@acme.dev" }));
    expect(await screen.findByText("Revoked the invite to bo@acme.dev")).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(1);
    await waitFor(() => expect(screen.getByText(/No pending invites/)).toBeTruthy());
  });

  it("resends as a fresh invite with the same address and role on an older server", async () => {
    const { services, f } = setup(true);
    renderWith(<InvitesSection owner />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Resend the invite to bo@acme.dev" }));
    expect(await screen.findByText("Sent a new invite to bo@acme.dev as Admin")).toBeTruthy();
    expect(f.of("DELETE", "/api/v1/invites/iv_1")).toHaveLength(1);
    expect(f.of("POST", "/api/v1/invites")[0]?.body).toEqual({ email: "bo@acme.dev", role: "admin" });
  });
});

/** Fills in the invite form as the owner and sends it; without a role, whatever the form has stays. */
async function invite(email: string, as?: string) {
  fireEvent.change(await screen.findByLabelText("Email"), { target: { value: email } });
  if (as) fireEvent.change(role(), { target: { value: as } });
  fireEvent.click(screen.getByRole("button", { name: "Invite" }));
}
const role = () => screen.getByLabelText<HTMLSelectElement>("Role");

describe("the role of an invite", () => {
  it("is Member again for the next person after an admin was invited, and the receipt says it", async () => {
    const { services, f } = setup(true);
    renderWith(<InvitesSection owner />, services);
    await invite("mai@acme.dev", "admin");
    expect(await screen.findByText("Invite sent to mai@acme.dev as Admin")).toBeTruthy();
    expect(role().value).toBe("member");
    await invite("chi@acme.dev");
    expect(await screen.findByText("Invite sent to chi@acme.dev as Member")).toBeTruthy();
    expect(f.of("POST", "/api/v1/invites").map((c) => c.body)).toEqual([
      { email: "mai@acme.dev", role: "admin" },
      { email: "chi@acme.dev", role: "member" },
    ]);
  });

  it.each([
    ["is Member again once the server refused the invite", 409, "conflict", "member"],
    ["stays as chosen when too many were sent just now", 429, "rate_limited", "admin"],
    ["stays as chosen when the sign-in ended meanwhile", 401, "unauthorized", "admin"],
    ["stays as chosen when the request took too long", 408, "timeout", "admin"],
    ["stays as chosen when the server failed", 500, "internal", "admin"],
  ])("%s", async (_, status, kind, then) => {
    const { services } = makeServices({
      "GET /api/v1/invites": () => ({ body: { invites: [] } }),
      "POST /api/v1/invites": () => ({ status, body: { error: { kind, message: "not now" } } }),
    });
    renderWith(<InvitesSection owner />, services);
    await invite("mai@acme.dev", "admin");
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(role().value).toBe(then);
    expect(screen.getByLabelText<HTMLInputElement>("Email").value).toBe("mai@acme.dev");
  });

  it("stays as chosen when the server couldn't be reached, and goes out with the next try", async () => {
    let online = false;
    const { services, f } = makeServices({
      "GET /api/v1/invites": () => ({ body: { invites: [] } }),
      "POST /api/v1/invites": (c) => {
        if (!online) throw new TypeError("Failed to fetch");
        return { body: { ...pending, ...(c.body as object), link: "https://cadenza.test/invite/x", emailed: true } };
      },
    });
    renderWith(<InvitesSection owner />, services);
    await invite("mai@acme.dev", "admin");
    expect(await screen.findByRole("alert")).toBeTruthy();
    online = true;
    fireEvent.click(screen.getByRole("button", { name: "Invite" }));
    expect(await screen.findByText("Invite sent to mai@acme.dev as Admin")).toBeTruthy();
    expect(f.of("POST", "/api/v1/invites").at(-1)?.body).toEqual({ email: "mai@acme.dev", role: "admin" });
    expect(role().value).toBe("member");
  });
});

/** Once it can be pressed: until the server's answers are in, a press does nothing. */
async function createLink() {
  const create = () => screen.getByRole("button", { name: "Create invite link" }) as HTMLButtonElement;
  await waitFor(() => expect(create().disabled).toBe(false));
  fireEvent.click(create());
}

it("makes a member link without email and ends it", async () => {
  let ended = false;
  const { services } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: { ...settings, mail_ready: false } }),
    "GET /api/v1/invites": () => ({
      body: { invites: [], links: [{ id: "l1", people: 3, used: 1, joined: ["Bo"], ended, expires_at: 1 }] },
    }),
    "POST /api/v1/invite-links": (c) => {
      expect(c.body).toEqual({ people: 1, days: 7 });
      return { body: { id: "l1", link: "https://example.org/#once" } };
    },
    "DELETE /api/v1/invite-links/l1": () => {
      ended = true;
      return { body: {} };
    },
  });
  renderWith(<InvitesSection />, services);
  await createLink();
  expect(await screen.findByText("https://example.org/#once")).toBeTruthy();
  expect(screen.getByText(/Joined: Bo/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "End link l1" }));
  await waitFor(() => expect(screen.queryByText("https://example.org/#once")).toBeNull());
  expect(ended).toBe(true);
});

it("says why a link names fewer people than it counts", async () => {
  const link = { invited_by: "Ada", people: 5, ended: true, expires_at: 1 };
  const links = [
    { ...link, id: "l1", used: 3, joined: ["Bo", "Cy"] },
    { ...link, id: "l2", used: 2, joined: [] },
    { ...link, id: "l3", used: 1, joined: ["Di"] },
  ];
  const { services } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: settings }),
    "GET /api/v1/invites": () => ({ body: { invites: [], links } }),
  });
  renderWith(<InvitesSection />, services);
  expect(await screen.findByText("Joined: Bo, Cy · 1 account deleted since")).toBeTruthy();
  expect(screen.getByText("Joined: 2 accounts deleted since")).toBeTruthy();
  expect(screen.getByText("Joined: Di")).toBeTruthy();
});

it("makes a member link for several people for thirty days", async () => {
  const { services } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: settings }),
    "GET /api/v1/invites": () => ({ body: { invites: [], links: [] } }),
    "POST /api/v1/invite-links": (c) => {
      expect(c.body).toEqual({ people: 4, days: 30 });
      return { body: { id: "l2", link: "https://example.org/#group" } };
    },
  });
  renderWith(<InvitesSection owner />, services);
  fireEvent.change(await screen.findByLabelText("People"), { target: { value: "4" } });
  fireEvent.change(screen.getByLabelText("Expires in"), { target: { value: "30" } });
  await createLink();
  expect(await screen.findByText("https://example.org/#group")).toBeTruthy();
});

it("distinguishes two unused links made minutes apart on the receipt and in the list", async () => {
  const link = { invited_by: "Ada", people: 1, used: 0, joined: [], ended: false, expires_at: 1800000000000 };
  const first = { ...link, id: "il_aaaaaaaaaaaaaaaaaabcdefghi" };
  const second = { ...link, id: "il_bbbbbbbbbbbbbbbbbjklmnopq", expires_at: link.expires_at + 60000 };
  const { services, f } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: settings }),
    "GET /api/v1/invites": () => ({ body: { invites: [], links: [first, second] } }),
    "POST /api/v1/invite-links": () => ({ body: { id: second.id, link: "https://example.org/#once" } }),
    [`DELETE /api/v1/invite-links/${second.id}`]: () => ({ body: {} }),
  });
  renderWith(<InvitesSection />, services);
  await createLink();
  const receipt = await screen.findByRole("status");
  expect(receipt.textContent).toContain("Link jklmnopq");
  expect(receipt.textContent).toContain("shown only now. Anyone with it can join as a member.");
  expect(screen.getByText("Link bcdefghi")).toBeTruthy();
  expect(screen.getByText("Link jklmnopq")).toBeTruthy();
  expect(screen.getByRole("button", { name: "End link bcdefghi" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "End link jklmnopq" }));
  await waitFor(() => expect(screen.queryByRole("status")).toBeNull());
  expect(f.of("DELETE", `/api/v1/invite-links/${second.id}`)).toHaveLength(1);
});

it("keeps the link section first while loading and retries there without offering unsupported links", async () => {
  let online = false;
  const { services } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: settings }),
    "GET /api/v1/invites": () => {
      if (!online) throw new TypeError("Failed to fetch");
      return { body: { invites: [] } };
    },
  });
  renderWith(<InvitesSection />, services);
  expect.soft(screen.getAllByRole("heading")[0]?.textContent).toBe("Invite by link");
  expect.soft(screen.queryByRole("button", { name: "Create invite link" })?.hasAttribute("disabled")).toBe(true);
  const retry = await screen.findByRole("button", { name: "Try again" });
  expect.soft(retry.closest("section")?.textContent).toContain("Invite by link");
  expect(screen.queryByRole("heading", { name: "Pending" })).toBeNull();
  online = true;
  fireEvent.click(retry);
  await screen.findByText(/No pending invites/);
  expect(screen.queryByRole("heading", { name: "Invite by link" })).toBeNull();
});

it("rejects an oversized count before sending it and lets the admin correct it", async () => {
  const { services, f } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: settings }),
    "GET /api/v1/invites": () => ({ body: { invites: [], links: [] } }),
    "POST /api/v1/invite-links": () => ({ body: { id: "l1", link: "https://example.org/#once" } }),
  });
  renderWith(<InvitesSection />, services);
  await screen.findByText(/No pending invites/);
  const people = screen.getByLabelText("People");
  const make = screen.getByRole("button", { name: "Create invite link" });
  fireEvent.change(people, { target: { value: "99999999999999999999999999" } });
  fireEvent.click(make);
  await waitFor(() => expect(screen.queryByRole("alert") ?? screen.queryByRole("status")).toBeTruthy());
  expect(f.of("POST", "/api/v1/invite-links")).toHaveLength(0);
  expect((await screen.findByRole("alert")).textContent).toMatch(/smaller number/);
  fireEvent.change(people, { target: { value: "12" } });
  fireEvent.click(make);
  await screen.findByText("https://example.org/#once");
  expect(screen.queryByRole("alert")).toBeNull();
});

it("keeps the expiry and inviter together and distinguishes full links from ended ones", async () => {
  const link = { invited_by: "Bo", people: 2, used: 0, joined: [], expires_at: new Date(2027, 0, 26).getTime() };
  const links = [
    { ...link, id: "open", ended: false },
    { ...link, id: "full", ended: true, used: 2 },
    { ...link, id: "closed", ended: true },
  ];
  const { services } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: settings }),
    "GET /api/v1/invites": () => ({ body: { invites: [], links } }),
  });
  renderWith(<InvitesSection />, services);
  await screen.findByText("Link open");
  expect.soft(screen.queryByText("0 of 2 joined · expires 26 Jan · by Bo")).toBeTruthy();
  expect.soft(screen.queryByText("2 of 2 joined · Full · by Bo")).toBeTruthy();
  expect.soft(screen.queryByText("0 of 2 joined · Ended · by Bo")).toBeTruthy();
  expect(screen.getByText("Link full").className).not.toBe(screen.getByText("Link open").className);
});

it("shows a failed End link in the row that was pressed", async () => {
  const links = ["first", "last"].map((id) => ({ id, people: 1, used: 0, joined: [], ended: false, expires_at: 1 }));
  const { services } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: settings }),
    "GET /api/v1/invites": () => ({ body: { invites: [], links } }),
    "DELETE /api/v1/invite-links/first": () => {
      throw new TypeError("Failed to fetch");
    },
  });
  renderWith(<InvitesSection />, services);
  const end = await screen.findByRole("button", { name: "End link first" });
  fireEvent.click(end);
  expect((await screen.findByRole("alert")).closest("li")).toBe(end.closest("li"));
});

it("says that the link is copied, and not the whole link again", async () => {
  vi.spyOn(clipboard, "copyText").mockResolvedValue(true);
  const { services } = makeServices({
    "GET /api/v1/auth/settings": () => ({ body: settings }),
    "GET /api/v1/invites": () => ({ body: { invites: [], links: [] } }),
    "POST /api/v1/invite-links": () => ({ body: { id: "l1", link: "https://example.org/#once" } }),
  });
  renderWith(<InvitesSection />, services);
  await createLink();
  fireEvent.click(await screen.findByRole("button", { name: "Copy" }));
  const button = await screen.findByRole("button", { name: "Copied" });
  expect(button.closest("[role=status], [aria-live]")).toBeNull();
  expect(screen.getByText("https://example.org/#once").closest("[role=status], [aria-live]")).toBeNull();
  expect(screen.getByText("The link is copied.").closest("[aria-live=polite]")).toBeTruthy();
});
