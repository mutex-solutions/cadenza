import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "../../app/App.tsx";
import { apiUrl } from "../../app/config.ts";
import { createServices } from "../../app/services.tsx";
import { fakeFetch, makeServices, renderWith } from "../../app/test/helpers.tsx";

const legal = {
  terms_url: "https://example.com/terms",
  terms_version: "2026-12",
  privacy_url: "https://example.com/privacy",
  support_url: "mailto:help@example.com",
};
const version = { body: { server: "1.0.0", api: 1, min_cli_version: "1.0.0", min_app_version: "0.1.0", setup_needed: true, legal } };

beforeEach(() => {
  history.replaceState(null, "", "/");
});

afterEach(() => vi.unstubAllGlobals());

describe("runtime config", () => {
  it("reads the API address from /config.js, without a trailing slash", () => {
    expect(apiUrl({ apiUrl: "https://api.example.com/ " })).toBe("https://api.example.com");
    expect(apiUrl({ apiUrl: "" })).toBe("");
    expect(apiUrl(undefined)).toBe("");
  });

  it("sends calls to that address with the session cookie", async () => {
    const f = fakeFetch({ "GET https://api.example.com/api/v1/version": () => ({ body: {} }) });
    const s = createServices({ baseUrl: "https://api.example.com", fetch: f.fetch, eventSource: null });
    await s.client.call("version");
    expect(f.calls[0]!.url).toBe("https://api.example.com/api/v1/version");
  });
});

describe("terms at first run", () => {
  it("needs the terms accepted and sends the version accepted", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/version": () => version,
      "POST /api/v1/auth/setup": () => ({ body: { token: "t", expires: 1 } }),
    });
    renderWith(<App />, services);
    const box = (await screen.findByRole("checkbox")) as HTMLInputElement;
    expect(box.required).toBe(true);
    expect(screen.getByRole("link", { name: "terms of service" }).getAttribute("href")).toBe(legal.terms_url);
    expect(screen.getByRole("link", { name: "Support" }).getAttribute("href")).toBe(legal.support_url);
    expect(screen.getByRole("link", { name: "Report content" }).getAttribute("href")).toBe("/report");
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "hunter22" } });
    fireEvent.change(screen.getByLabelText("Type it again"), { target: { value: "hunter22" } });
    fireEvent.click(box);
    fireEvent.click(screen.getByRole("button", { name: "Save password" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/auth/setup")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/auth/setup")[0]!.body).toEqual({ password: "hunter22", accept_terms: "2026-12" });
  });
});

/** Fills in the counter-notice form and sends it. */
async function sendCounter() {
  fireEvent.change(await screen.findByLabelText("Why the takedown is a mistake"), { target: { value: "I wrote it" } });
  fireEvent.change(screen.getByLabelText("Your name"), { target: { value: "Bo" } });
  fireEvent.change(screen.getByLabelText("Your email"), { target: { value: "bo@example.com" } });
  fireEvent.change(screen.getByLabelText("Your postal address"), { target: { value: "1 Road" } });
  fireEvent.click(screen.getByLabelText(/removed by mistake/));
  fireEvent.click(screen.getByLabelText(/I consent to the jurisdiction/));
  fireEvent.change(screen.getByLabelText("Signature: type your full name"), { target: { value: "Bo" } });
  fireEvent.click(screen.getByRole("button", { name: "Send counter-notice" }));
}

describe("report pages", () => {
  it("open without signing in and send a takedown notice with its statements", async () => {
    history.replaceState(null, "", "/report?url=https%3A%2F%2Fcadenza.example.com%2Fp%2Fabc");
    const { services, f } = makeServices({ "POST /api/v1/reports": () => ({ body: { id: "rp_1", status: "received" } }) });
    renderWith(<App />, services);
    const url = (await screen.findByLabelText("Address of the content")) as HTMLInputElement;
    expect(url.value).toBe("https://cadenza.example.com/p/abc");
    expect(screen.queryByText(/We read every report/)).toBeNull();
    fireEvent.change(screen.getByLabelText("What is wrong"), { target: { value: "copyright" } });
    fireEvent.change(screen.getByLabelText("Which work it copies, and where the original is"), { target: { value: "my photo" } });
    fireEvent.change(screen.getByLabelText("Your name"), { target: { value: "Ana" } });
    fireEvent.change(screen.getByLabelText("Your email"), { target: { value: "ana@example.com" } });
    fireEvent.click(screen.getByLabelText(/I believe in good faith/));
    fireEvent.click(screen.getByLabelText(/The information in this notice is accurate/));
    fireEvent.change(screen.getByLabelText("Signature: type your full name"), { target: { value: "Ana Example" } });
    fireEvent.click(screen.getByRole("button", { name: "Send report" }));
    expect(await screen.findByText("Report received")).toBeTruthy();
    expect(f.of("GET", "/api/v1/me")).toHaveLength(0);
    expect(f.of("POST", "/api/v1/reports")[0]!.body).toEqual({
      url: "https://cadenza.example.com/p/abc",
      reason: "copyright",
      name: "Ana",
      email: "ana@example.com",
      details: "my photo",
      good_faith: true,
      accurate: true,
      signature: "Ana Example",
    });
  });

  /** Sends a report for the reason, with everything the form asks for. */
  async function sendReport(reason: "copyright" | "malware") {
    history.replaceState(null, "", "/report?url=https%3A%2F%2Fc.test%2Fp%2Fabc");
    fireEvent.change(await screen.findByLabelText("What is wrong"), { target: { value: reason } });
    const details = screen.getByLabelText(reason === "copyright" ? /Which work it copies/ : "Details");
    fireEvent.change(details, { target: { value: "my words" } });
    fireEvent.change(screen.getByLabelText("Address of the content"), { target: { value: "https://c.test/p/abc" } });
    fireEvent.change(screen.getByLabelText("Your name"), { target: { value: "Ana" } });
    fireEvent.change(screen.getByLabelText("Your email"), { target: { value: "ana@example.com" } });
    if (reason === "copyright") {
      for (const box of screen.getAllByRole("checkbox")) fireEvent.click(box);
      fireEvent.change(screen.getByLabelText("Signature: type your full name"), { target: { value: "Ana" } });
    }
    fireEvent.click(screen.getByRole("button", { name: "Send report" }));
  }

  it("says that a report was only counted, never that it was received", async () => {
    history.replaceState(null, "", "/report");
    const { services } = makeServices({ "POST /api/v1/reports": () => ({ body: { id: "rp_other", status: "counted" } }) });
    renderWith(<App />, services);
    await sendReport("malware");
    expect(await screen.findByText("Already being looked at")).toBeTruthy();
    expect(within(screen.getByRole("main")).getByRole("status").textContent).toContain("what you wrote was not kept");
    expect(screen.queryByText("Report received")).toBeNull();
    expect(document.body.textContent).not.toContain("rp_other");
  });

  it("says that a notice was not stored and where to send it, and keeps the words", async () => {
    history.replaceState(null, "", "/report");
    const error = { kind: "conflict", message: "your report was not stored: full", fix: "send your notice to help@example.com instead" };
    const { services } = makeServices({ "POST /api/v1/reports": () => ({ status: 409, body: { error } }) });
    renderWith(<App />, services);
    await sendReport("copyright");
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toBe("Your report was not stored: full.Send your notice to help@example.com instead.");
    expect((screen.getByLabelText(/Which work it copies/) as HTMLTextAreaElement).value).toBe("my words");
    expect(screen.queryByText("Report received")).toBeNull();
  });

  it("sends the version the page showed, but not with another address", async () => {
    history.replaceState(null, "", "/report?url=https%3A%2F%2Fc.test%2Fp%2Fabc&version=3");
    const { services, f } = makeServices({
      "POST /api/v1/reports": () => ({ status: 500, body: { error: { kind: "internal", message: "down" } } }),
    });
    renderWith(<App />, services);
    const url = await screen.findByLabelText("Address of the content");
    fireEvent.change(screen.getByLabelText("What is wrong"), { target: { value: "malware" } });
    fireEvent.change(screen.getByLabelText("Details"), { target: { value: "bad file" } });
    fireEvent.change(screen.getByLabelText("Your name"), { target: { value: "Ana" } });
    fireEvent.change(screen.getByLabelText("Your email"), { target: { value: "ana@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Send report" }));
    await screen.findByText("Down.");
    expect(f.of("POST", "/api/v1/reports")[0]!.body).toMatchObject({ url: "https://c.test/p/abc", version: 3 });
    fireEvent.change(url, { target: { value: "https://c.test/p/other" } });
    fireEvent.click(screen.getByRole("button", { name: "Send report" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/reports")).toHaveLength(2));
    expect(f.of("POST", "/api/v1/reports")[1]!.body).not.toHaveProperty("version");
  });

  it("sends the report without a version that can't be one", async () => {
    history.replaceState(null, "", "/report?url=https%3A%2F%2Fc.test%2Fp%2Fabc&version=1.5");
    const { services, f } = makeServices({ "POST /api/v1/reports": () => ({ body: { id: "rp_1", status: "received" } }) });
    renderWith(<App />, services);
    fireEvent.change(await screen.findByLabelText("What is wrong"), { target: { value: "malware" } });
    fireEvent.change(screen.getByLabelText("Details"), { target: { value: "bad file" } });
    fireEvent.change(screen.getByLabelText("Your name"), { target: { value: "Ana" } });
    fireEvent.change(screen.getByLabelText("Your email"), { target: { value: "ana@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Send report" }));
    await screen.findByText("Report received");
    expect(f.of("POST", "/api/v1/reports")[0]!.body).not.toHaveProperty("version");
  });

  it("sends the human check's token when the server uses Turnstile", async () => {
    history.replaceState(null, "", "/report?url=https%3A%2F%2Fcadenza.example.com%2Fp%2Fabc");
    const rendered: Record<string, unknown>[] = [];
    let pass: (token: string) => void = () => {};
    vi.stubGlobal("turnstile", {
      render: (_el: HTMLElement, o: Record<string, unknown>) => {
        rendered.push(o);
        pass = o.callback as (token: string) => void;
        return "w1";
      },
      reset: vi.fn(),
      remove: vi.fn(),
    });
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({
        body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, turnstile_site_key: "site-key" },
      }),
      "POST /api/v1/reports": () => ({ body: { id: "rp_1", status: "received" } }),
    });
    renderWith(<App />, services);
    fireEvent.change(await screen.findByLabelText("What is wrong"), { target: { value: "malware" } });
    fireEvent.change(screen.getByLabelText("Details"), { target: { value: "bad file" } });
    fireEvent.change(screen.getByLabelText("Your name"), { target: { value: "Ana" } });
    fireEvent.change(screen.getByLabelText("Your email"), { target: { value: "ana@example.com" } });
    const send = screen.getByRole("button", { name: "Send report" }) as HTMLButtonElement;
    await waitFor(() => expect(rendered).toHaveLength(1));
    expect(rendered[0]).toMatchObject({ sitekey: "site-key", action: "report", appearance: "interaction-only", size: "flexible" });
    expect(send.disabled).toBe(false);
    fireEvent.click(send);
    expect(await screen.findByRole("button", { name: "Checking…" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/reports")).toHaveLength(0);
    act(() => pass("tok-1"));
    expect(await screen.findByText("Report received")).toBeTruthy();
    expect(f.of("POST", "/api/v1/reports")[0]!.body).toMatchObject({ reason: "malware", turnstile: "tok-1" });
  });

  it("says when the check couldn't start, and tries again", async () => {
    history.replaceState(null, "", "/report");
    let versions = 0;
    let renders = 0;
    vi.stubGlobal("turnstile", {
      render: () => {
        renders++;
        if (renders === 1) throw new Error("bad site key");
        return "w1";
      },
      reset: vi.fn(),
      remove: vi.fn(),
    });
    const { services } = makeServices({
      "GET /api/v1/version": () =>
        ++versions === 1
          ? { status: 503, body: { error: { kind: "unavailable", message: "down" } } }
          : { body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, turnstile_site_key: "k" } },
    });
    renderWith(<App />, services);
    expect(await screen.findByText(/Couldn't reach the server to verify you're human/)).toBeTruthy();
    expect((screen.getByRole("button", { name: "Send report" }) as HTMLButtonElement).disabled).toBe(false);
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText(/didn't start/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(renders).toBe(2));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it.each([
    ["/report", "Send report", "These are required: Address of the content, What is wrong, Details, Your name and Your email."],
    [
      "/report/counter",
      "Send counter-notice",
      "These are required: Report number, Why the takedown is a mistake, Your name, Your email, Your postal address and Signature." +
        "Confirm all required statements.",
    ],
  ])("names every missing field on %s before posting", async (path, label, problems) => {
    history.replaceState(null, "", path);
    const { services, f } = makeServices({});
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("button", { name: label }));
    expect(screen.getByRole("alert").textContent).toBe(problems);
    expect(f.calls.some((c) => c.method === "POST")).toBe(false);
  });

  it("names the one field left, a mistyped address and email, and puts focus on the first", async () => {
    history.replaceState(null, "", "/report");
    const { services, f } = makeServices({});
    renderWith(<App />, services);
    const send = await screen.findByRole("button", { name: "Send report" });
    fireEvent.change(screen.getByLabelText("Address of the content"), { target: { value: "not an address" } });
    fireEvent.change(screen.getByLabelText("What is wrong"), { target: { value: "other" } });
    fireEvent.change(screen.getByLabelText("Details"), { target: { value: "It is spam" } });
    fireEvent.change(screen.getByLabelText("Your email"), { target: { value: "mai" } });
    fireEvent.click(send);
    const said = [...screen.getByRole("alert").querySelectorAll("p")].map((p) => p.textContent);
    expect(said).toEqual(["Your name is required.", "Enter a full address, including https://.", "Enter a valid email address."]);
    expect(document.activeElement).toBe(screen.getByLabelText("Address of the content"));
    expect(f.calls.some((c) => c.method === "POST")).toBe(false);
  });

  it("sends a counter-notice for the report in the address", async () => {
    history.replaceState(null, "", "/report/counter?id=rp_1");
    const restore = Date.UTC(2026, 11, 28);
    const { services, f } = makeServices({
      "POST /api/v1/reports/rp_1/counter": () => ({ body: { id: "rp_1", status: "countered", restore_after: restore } }),
    });
    renderWith(<App />, services);
    // What the form says and what it sends about it go together: the reporter's page follows sender_shown.
    await screen.findByLabelText("Your postal address");
    expect(screen.getByText(/The reporter will see/).textContent).toMatch(
      /The reporter will see what you write, with your name, email, postal address and signature\.$/,
    );
    await sendCounter();
    expect(await screen.findByText("Counter-notice received")).toBeTruthy();
    expect(f.of("POST", "/api/v1/reports/rp_1/counter")[0]!.body).toMatchObject({
      sender_shown: true,
      address: "1 Road",
      consent_jurisdiction: true,
      turnstile: "",
    });
  });

  it("sends the human check's token with a counter-notice", async () => {
    history.replaceState(null, "", "/report/counter?id=rp_1");
    const actions: unknown[] = [];
    vi.stubGlobal("turnstile", {
      render: (_el: HTMLElement, o: Record<string, unknown>) => {
        actions.push(o.action);
        (o.callback as (token: string) => void)("tok-2");
        return "w1";
      },
      reset: vi.fn(),
      remove: vi.fn(),
    });
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({
        body: { server: "1", api: 1, min_cli_version: "1", setup_needed: false, turnstile_site_key: "site-key" },
      }),
      "POST /api/v1/reports/rp_1/counter": () => ({ body: { id: "rp_1", status: "countered", restore_after: Date.UTC(2026, 11, 28) } }),
    });
    renderWith(<App />, services);
    await sendCounter();
    expect(await screen.findByText("Counter-notice received")).toBeTruthy();
    expect(actions).toEqual(["counter"]);
    expect(f.of("POST", "/api/v1/reports/rp_1/counter")[0]!.body).toMatchObject({ turnstile: "tok-2" });
  });

  it("shows the server's error, such as an address on another server", async () => {
    history.replaceState(null, "", "/report");
    const { services } = makeServices({
      "POST /api/v1/reports": () => ({
        status: 400,
        body: { error: { kind: "invalid", message: "elsewhere.example is not on this server", fix: "report it there" } },
      }),
    });
    renderWith(<App />, services);
    fireEvent.change(await screen.findByLabelText("Address of the content"), { target: { value: "https://elsewhere.example/p/x" } });
    fireEvent.change(screen.getByLabelText("What is wrong"), { target: { value: "phishing" } });
    fireEvent.change(screen.getByLabelText("Details"), { target: { value: "steals passwords" } });
    fireEvent.change(screen.getByLabelText("Your name"), { target: { value: "Ana" } });
    fireEvent.change(screen.getByLabelText("Your email"), { target: { value: "ana@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Send report" }));
    expect(await screen.findByText(/is not on this server/)).toBeTruthy();
  });
});
