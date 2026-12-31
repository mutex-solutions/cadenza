import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { SSOSettings } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { SigninMethodsPanel } from "./SigninMethodsPanel.tsx";

const acme: SSOSettings = {
  on: true,
  name: "Acme",
  issuer: "https://id.acme.dev",
  client_id: "cadenza",
  domains: ["acme.dev", "acme.com"],
  group: "staff",
  admin_group: "admins",
  only: false,
};

/** The company SSO form, opened while the server had `sso`; the server saves as each version of it does. */
async function open(features: string[], sso: SSOSettings = acme) {
  const server = { passkey: true, email_link: true, password: false, mail_ready: true, owner_password: true, redirect_uri: "", sso };
  const save = (c: { body?: unknown }) => {
    const { sso_change, ...rest } = c.body as { sso_change?: object };
    Object.assign(server, rest);
    if (sso_change && features.includes("one-sso-setting")) server.sso = { ...server.sso, ...sso_change };
    return { body: server };
  };
  const { services, f } = makeServices({
    "GET /api/v1/version": () => ({ body: { features } }),
    "GET /api/v1/auth/settings": () => ({ body: structuredClone(server) }),
    "POST /api/v1/auth/settings": save,
    "POST /api/v1/auth/settings/change": save,
  });
  renderWith(<SigninMethodsPanel />, services);
  fireEvent.click(await screen.findByRole("button", { name: /Company SSO/ }));
  const sheet = within(screen.getByRole("dialog", { name: "Company SSO" }));
  return {
    server,
    type: (label: string, value: string) => fireEvent.change(sheet.getByLabelText(label), { target: { value } }),
    only: () => fireEvent.click(sheet.getByRole("switch", { name: "SSO only" })),
    /** Presses Save; what was sent. */
    save: async () => {
      fireEvent.click(sheet.getByRole("button", { name: "Save" }));
      await waitFor(() => expect(screen.queryByRole("dialog", { name: "Company SSO" })).toBeNull());
      const sent = f.calls.filter((c) => c.method === "POST");
      expect(sent).toHaveLength(1);
      return sent[0];
    },
  };
}

const NEW = ["one-setting", "one-sso-setting"];
const DOMAINS = "Who can join (email domains)";

describe.each([
  ["this server", NEW, "/api/v1/auth/settings/change"],
  ["a server that takes company SSO only whole", ["one-setting"], "/api/v1/auth/settings/change"],
  ["a server that takes only everything at once", [], "/api/v1/auth/settings"],
])("a company SSO form opened long ago, on %s", (_name, features, path) => {
  it("saves the name and keeps what another admin changed meanwhile", async () => {
    const form = await open(features);
    form.server.password = true;
    form.server.sso = { ...acme, domains: ["acme.com"], group: "", only: true };
    form.type("Name on the button", "Acme SSO");
    expect((await form.save())?.url).toBe(path);
    expect(form.server.sso).toEqual({ ...acme, name: "Acme SSO", domains: ["acme.com"], group: "", only: true });
    expect(form.server.password).toBe(true);
  });

  it("wins with a field both changed", async () => {
    const form = await open(features);
    form.server.sso = { ...acme, name: "Theirs", domains: ["acme.com"] };
    form.type(DOMAINS, "acme.org");
    form.type("Name on the button", "Mine");
    await form.save();
    expect(form.server.sso).toEqual({ ...acme, name: "Mine", domains: ["acme.org"] });
  });

  it("leaves company SSO off when it was removed meanwhile", async () => {
    const form = await open(features);
    form.server.sso = { on: false, name: "company SSO", issuer: "", client_id: "" };
    form.type("Name on the button", "Acme SSO");
    await form.save();
    expect(form.server.sso).toEqual({ on: false, name: "Acme SSO", issuer: "", client_id: "" });
    expect(screen.getByText(/^Off\. Keycloak/)).toBeTruthy();
  });

  it("doesn't put a new secret beside another issuer's client ID", async () => {
    const form = await open(features);
    form.server.sso = { ...acme, issuer: "https://login.acme.dev", client_id: "theirs" };
    form.type("Client secret", "s3cret");
    const { sso, sso_change } = (await form.save())?.body as { sso?: SSOSettings; sso_change?: object };
    // The server refuses a secret whose client ID is missing.
    if (sso) expect(sso).toMatchObject({ issuer: acme.issuer, client_id: "", client_secret: "s3cret" });
    else expect(sso_change).toEqual({ issuer: acme.issuer, client_secret: "s3cret" });
  });
});

describe("the company SSO form sends only what was changed", () => {
  const off: SSOSettings = { on: false, name: "", issuer: "", client_id: "" };
  type Form = Awaited<ReturnType<typeof open>>;
  it.each<[string, SSOSettings, (f: Form) => void, object]>([
    ["nothing", acme, () => {}, {}],
    ["spaces and a slash", acme, (f) => (f.type("Issuer URL", " https://id.acme.dev/ "), f.type(DOMAINS, "acme.dev,acme.com")), {}],
    ["no domains", acme, (f) => f.type(DOMAINS, ""), { domains: [] }],
    ["no admin group", acme, (f) => f.type("Admin group", ""), { admin_group: "" }],
    ["SSO only", acme, (f) => f.only(), { only: true }],
    ["the client ID, with its issuer", acme, (f) => f.type("Client ID", "c2"), { issuer: acme.issuer, client_id: "c2" }],
    ["the secret, with its issuer", acme, (f) => f.type("Client secret", "s"), { issuer: acme.issuer, client_secret: "s" }],
    [
      "another issuer, with its client ID and secret",
      acme,
      (f) => (f.type("Issuer URL", "https://login.acme.dev"), f.type("Client secret", "s")),
      { issuer: "https://login.acme.dev", client_id: "cadenza", client_secret: "s" },
    ],
    [
      "company SSO for the first time",
      off,
      (f) => (f.type("Issuer URL", "https://id.acme.dev"), f.type("Client ID", "c"), f.type("Client secret", "s")),
      { on: true, issuer: "https://id.acme.dev", client_id: "c", client_secret: "s" },
    ],
    ["company SSO on again", { ...acme, on: false }, () => {}, { on: true }],
  ])("%s", async (_name, before, edit, sent) => {
    const form = await open(NEW, before);
    edit(form);
    expect((await form.save())?.body).toEqual({ sso_change: sent });
  });
});
