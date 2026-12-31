import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { SigninPage } from "./SigninPage.tsx";

const legal = { terms_url: "https://example.com/terms", terms_version: "2026-12" };

afterEach(() => {
  vi.restoreAllMocks();
  history.replaceState(null, "", "/");
});

function open(onDone = vi.fn(), resend_in = 0) {
  const { services, f } = makeServices({
    "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: true, password: false } }),
    "GET /api/v1/version": () => ({
      body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, mode: "public", signup: "open", legal },
    }),
    "POST /api/v1/auth/email": () => ({ body: { attempt: "att1", expires: 1, resend_in } }),
    "POST /api/v1/auth/email/code": () => ({ body: { token: "t" } }),
  });
  return { f, onDone, close: renderWith(<SigninPage onDone={onDone} here={false} />, services).unmount };
}
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
async function ask() {
  fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "mai@acme.dev" } });
  fireEvent.click(await screen.findByRole("checkbox", { name: /terms of service/ }));
  press("Email me a sign-in code");
  await screen.findByText("Enter the code we sent to mai@acme.dev.");
  await waitFor(() => expect(sessionStorage.getItem("cadenza.emailCode")).toBeTruthy());
}
/** A reload closes the page without taking its screens down first. */
function reload(page: { close: () => void }) {
  const kept = { ...sessionStorage } as Record<string, string>;
  page.close();
  for (const [k, v] of Object.entries(kept)) sessionStorage.setItem(k, v);
}

it("asks a new member of an open server for the terms without speaking of setting it up", async () => {
  const { f } = open();
  await screen.findByRole("checkbox", { name: /terms of service/ });
  fireEvent.change(screen.getByLabelText("Email"), { target: { value: "mai@acme.dev" } });
  press("Email me a sign-in code");
  expect((await screen.findByRole("alert")).textContent).toBe("Accept the terms to continue.");
  expect(f.of("POST", "/api/v1/auth/email")).toHaveLength(0);
});

it("a reload keeps the address, the code field and the terms accepted", async () => {
  const first = open();
  await ask();
  expect(JSON.stringify({ ...localStorage })).not.toMatch(/mai@acme|att1/);
  reload(first);

  const { f, onDone } = open();
  await screen.findByText("Enter the code we sent to mai@acme.dev.");
  press("Resend");
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/auth/email").map((c) => c.body)).toEqual([{ email: "mai@acme.dev", accept_terms: "2026-12" }]),
  );
  fireEvent.change(screen.getByLabelText("Code"), { target: { value: "123456" } });
  press("Sign in");
  await waitFor(() => expect(onDone).toHaveBeenCalled());
  expect(f.of("POST", "/api/v1/auth/email/code")[0]!.body).toEqual({ attempt: "att1", code: "123456" });
  expect(JSON.stringify({ ...sessionStorage })).not.toMatch(/mai@acme|att1/);
});

it("counts down to Resend from when the email went out, however often the page is reloaded", async () => {
  let page = open(vi.fn(), 30);
  await ask();
  const left = () => Number(/\d+/.exec(screen.getByText(/^Resend/).textContent ?? "")?.[0]);
  // As if the email had gone out so much earlier: the first reload takes time off, the second takes no more of it.
  const sent = JSON.parse(sessionStorage.getItem("cadenza.emailCode")!) as { resendAt: number };
  sessionStorage.setItem("cadenza.emailCode", JSON.stringify({ ...sent, resendAt: sent.resendAt - 10_000 }));
  for (let i = 0; i < 2; i++) {
    reload(page);
    page = open();
    await screen.findByText(/^Resend/);
    expect(left()).toBeGreaterThan(10);
    expect(left()).toBeLessThanOrEqual(20);
  }
});

it("starts again after another email was asked for, or once the code ran out", async () => {
  const first = open();
  await ask();
  press("Use a different email");
  reload(first);
  const second = open();
  await ask();
  reload(second);
  const later = Date.now() + 10 * 60_000;
  vi.spyOn(Date, "now").mockReturnValue(later);
  open();
  expect(await screen.findByLabelText("Email")).toBeTruthy();
  expect(screen.queryByLabelText("Code")).toBeNull();
});

it("forgets the code screen once it is left for another one", async () => {
  const page = open();
  await ask();
  page.close();
  expect(JSON.stringify({ ...sessionStorage })).not.toMatch(/mai@acme|att1/);
  open();
  expect(await screen.findByLabelText("Email")).toBeTruthy();
  expect(screen.queryByLabelText("Code")).toBeNull();
});
