import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Report } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { ContentReports } from "./ContentReports.tsx";

const report = (extra: Partial<Report> = {}): Report => ({
  id: "rp_1",
  reason: "phishing",
  path: "/p/abc",
  name: "Ana",
  email: "ana@example.com",
  details: "asks for bank passwords",
  status: "received",
  created_at: Date.now() - 3_600_000,
  ...extra,
});

const countered = report({
  status: "countered",
  counter: {
    name: "Bo",
    email: "bo@example.com",
    address: "1 Main St",
    details: "it is mine",
    signature: "Bo",
    at: 1,
    restore_after: 2,
  },
});

describe("ContentReports", () => {
  it("keeps a stored address readable and encodes it in the reply link", async () => {
    const email = "ana+one?cc=x&y%20@example.com";
    const { services } = makeServices({
      "GET /api/v1/reports": () => ({ body: { reports: [report({ email })] } }),
    });
    renderWith(<ContentReports />, services);
    expect((await screen.findByRole("link", { name: email })).getAttribute("href")).toBe("mailto:ana%2Bone%3Fcc%3Dx%26y%2520@example.com");
  });

  it("lists reports to decide and takes one down after asking", async () => {
    let reports = [report(), report({ id: "rp_2", status: "rejected" })];
    const { services, f } = makeServices({
      "GET /api/v1/reports": () => ({ body: { reports } }),
      "POST /api/v1/reports/rp_1/decide": () => {
        reports = [report({ status: "disabled" }), reports[1]!];
        return { body: reports[0] };
      },
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText("1 to decide · 1 decided")).toBeTruthy();
    expect(screen.getByText("Phishing")).toBeTruthy();
    expect(screen.getByRole("link", { name: "/p/abc" }).getAttribute("href")).toBe("/p/abc");
    expect(screen.getByRole("link", { name: "ana@example.com" }).getAttribute("href")).toBe("mailto:ana@example.com");
    expect(screen.getByText("asks for bank passwords")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Take down" }));
    const confirm = screen.getByRole("dialog", { name: "Take it down?" });
    expect(f.of("POST", "/api/v1/reports/rp_1/decide")).toHaveLength(0);
    fireEvent.click(within(confirm).getByRole("button", { name: "Take down" }));
    expect(await screen.findByText("Taken down")).toBeTruthy();
    expect(f.of("POST", "/api/v1/reports/rp_1/decide")[0]?.body).toEqual({ action: "disable" });
    expect(await screen.findByRole("button", { name: "Restore" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Keep down for good" })).toBeTruthy();
  });

  it("shows what the page held when it was reported, and says when the reporter saw an older version", async () => {
    const at = new Date(2026, 11, 12, 9, 5).getTime();
    const { services } = makeServices({
      "GET /api/v1/reports": () => ({
        body: {
          reports: [
            report({ shown: { title: "Prize", summary: "Type your password", version: 3, at, seen_version: 2 } }),
            report({ id: "rp_2", path: "/s/x", shown: { version: 2, at, seen_version: 1 } }),
            report({ id: "rp_3", path: "/p/old" }),
          ],
        },
      }),
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText("Reported: “Prize”, version 3 from 12 Dec 2026, 09:05. The reporter had version 2 open.")).toBeTruthy();
    expect(screen.getByLabelText("Text when it was reported").textContent).toBe("Type your password");
    // The reporter's words come under their name, before the page's: the two must not be mixed up.
    const row = screen.getByRole("link", { name: "/p/abc" }).closest("li")?.textContent ?? "";
    expect(row).toMatch(/From Ana.*asks for bank passwords.*Reported: “Prize”.*Type your password/);
    expect(
      screen.getByText(
        "A copy sent to a person, version 2 from 12 Dec 2026, 09:05. Its title and text are not kept here. The reporter had version 1 open.",
      ),
    ).toBeTruthy();
    expect(screen.getByRole("link", { name: "/p/old" }).closest("li")?.textContent).not.toContain("version");
  });

  it("says that a long text is only the beginning, and shows all of it on demand", async () => {
    let fail = true;
    const shown = { title: "Prize", summary: "First", version: 1, at: 1 };
    const { services } = makeServices({
      "GET /api/v1/reports": () => ({ body: { reports: [report({ shown: { ...shown, cut: true } })] } }),
      "GET /api/v1/reports/rp_1": () =>
        fail
          ? { status: 500, body: { error: { kind: "internal", message: "down" } } }
          : { body: report({ shown: { ...shown, summary: "First and last" } }) },
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText(/This is only the beginning/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show all of it" }));
    expect(await screen.findByText("Down.")).toBeTruthy();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Show all of it" }));
    await waitFor(() => expect(screen.getByLabelText("Text when it was reported").textContent).toBe("First and last"));
    expect(screen.queryByText(/only the beginning/)).toBeNull();
    expect(screen.queryByText("Down.")).toBeNull();
  });

  it("rejects a report without asking, and keeps the server's error", async () => {
    let calls = 0;
    const { services, f } = makeServices({
      "GET /api/v1/reports": () => ({ body: { reports: [report()] } }),
      "POST /api/v1/reports/rp_1/decide": () => {
        calls += 1;
        return calls === 1 ? { status: 409, body: { error: { kind: "conflict", message: "decided meanwhile" } } } : { body: report() };
      },
    });
    renderWith(<ContentReports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Nothing to take down" }));
    expect(await screen.findByText("Decided meanwhile.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Nothing to take down" }));
    expect(await screen.findByText("Report rejected")).toBeTruthy();
    expect(f.of("POST", "/api/v1/reports/rp_1/decide")[1]?.body).toEqual({ action: "reject" });
  });

  it("says that a counter-notice was passed on only when its email went out", async () => {
    const sent = { ...countered, id: "rp_2", counter: { ...countered.counter!, details: "I drew it", passed_on: true } };
    const { services } = makeServices({ "GET /api/v1/reports": () => ({ body: { reports: [countered, sent] } }) });
    renderWith(<ContentReports />, services);
    expect((await screen.findByText(/“I drew it”/)).textContent).toMatch(/It was passed on to the person who reported it\.$/);
    expect(screen.getAllByText(/It was passed on/)).toHaveLength(1);
  });

  it("shows a counter-notice and asks before keeping the content down", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/reports": () => ({ body: { reports: [countered] } }),
      "POST /api/v1/reports/rp_1/decide": () => ({ body: { ...countered, status: "upheld" } }),
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText(/Counter-notice from Bo/)).toBeTruthy();
    expect(screen.getByText(/“it is mine”/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Keep down for good" }));
    fireEvent.click(
      within(screen.getByRole("dialog", { name: "Keep it down for good?" })).getByRole("button", { name: "Keep down for good" }),
    );
    expect(await screen.findByText("Kept down for good")).toBeTruthy();
    expect(f.of("POST", "/api/v1/reports/rp_1/decide")[0]?.body).toEqual({ action: "uphold" });
  });

  it("sets a counter-notice from the wrong person aside after asking, and says so on the report", async () => {
    let now = countered;
    const { services, f } = makeServices({
      "GET /api/v1/reports": () => ({ body: { reports: [now] } }),
      "POST /api/v1/reports/rp_1/decide": () => {
        now = { ...countered, status: "disabled" };
        return { body: now };
      },
    });
    renderWith(<ContentReports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Set counter-notice aside" }));
    const ask = screen.getByRole("dialog", { name: "Set this counter-notice aside?" });
    expect(f.of("POST", "/api/v1/reports/rp_1/decide")).toHaveLength(0);
    fireEvent.click(within(ask).getByRole("button", { name: "Set aside" }));
    expect(await screen.findByText("Counter-notice set aside")).toBeTruthy();
    expect(f.of("POST", "/api/v1/reports/rp_1/decide")[0]?.body).toEqual({ action: "reopen" });
    expect(await screen.findByText(/A counter-notice from Bo was set aside/)).toBeTruthy();
    expect(screen.queryByText(/it can be restored from/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Set counter-notice aside" })).toBeNull();
  });

  it("shows the reports page by page, and reads as many again after a decision", async () => {
    let all = Array.from({ length: 120 }, (_, i) => report({ id: `rp_${i}`, path: `/p/${i}` }));
    const { services, f } = makeServices({
      "GET /api/v1/reports": (c) => {
        const q = new URL(c.url, "https://c.test").searchParams;
        const from = Number(q.get("cursor") ?? 0);
        const to = from + Number(q.get("limit"));
        return { body: { reports: all.slice(from, to), next: to < all.length ? String(to) : undefined, pending: all.length, decided: 7 } };
      },
      "POST /api/v1/reports/rp_0/decide": () => {
        all = all.slice(1);
        return { body: report({ id: "rp_0", status: "rejected" }) };
      },
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText("120 to decide · 7 decided")).toBeTruthy();
    expect(screen.getAllByRole("button", { name: "Take down" })).toHaveLength(50);
    fireEvent.click(screen.getByRole("button", { name: "Show more" }));
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Take down" })).toHaveLength(100));
    fireEvent.click(screen.getAllByRole("button", { name: "Nothing to take down" })[0]!);
    expect(await screen.findByText("119 to decide · 7 decided")).toBeTruthy();
    expect(screen.getAllByRole("button", { name: "Take down" })).toHaveLength(100);
    fireEvent.click(screen.getByRole("button", { name: "Show more" }));
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Take down" })).toHaveLength(119));
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
    expect(f.of("GET", "/api/v1/reports")).toHaveLength(5);
  });

  it("says how many more reports about the page were only counted", async () => {
    const { services } = makeServices({
      "GET /api/v1/reports": () => ({ body: { reports: [report({ more: 1 }), report({ id: "rp_2", more: 12 }), report({ id: "rp_3" })] } }),
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText("1 more report about this page came later. Only their number is kept.")).toBeTruthy();
    expect(screen.getByText("12 more reports about this page came later. Only their number is kept.")).toBeTruthy();
    expect(screen.getAllByText(/Only their number is kept/)).toHaveLength(2);
  });

  it("leaves a report about your own page to another admin, without who sent it", async () => {
    const { services } = makeServices({
      "GET /api/v1/reports": () => ({ body: { reports: [report({ own: true, name: "", email: "", details: "" })] } }),
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText(/This is about your own page, so another admin decides it/)).toBeTruthy();
    expect(screen.getByRole("link", { name: "/p/abc" })).toBeTruthy();
    expect(screen.queryByText(/^From/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Take down" })).toBeNull();
  });

  it("doesn't say that a report about your own page waits for you", async () => {
    const { services } = makeServices({
      "GET /api/v1/reports": () => ({
        body: { reports: [report({ own: true, name: "", email: "", details: "" }), report({ id: "rp_2", path: "/p/other" })] },
      }),
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText("1 to decide · 1 for another admin")).toBeTruthy();
    expect(screen.getAllByText(/waiting for another admin/)).toHaveLength(1);
    expect(screen.getAllByText(/waiting for you/)).toHaveLength(1);
  });

  it("shows a retryable error when reports fail to load", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /api/v1/reports": () =>
        fail ? { status: 500, body: { error: { kind: "internal", message: "reports down" } } } : { body: { reports: [] } },
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText("Reports down.")).toBeTruthy();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.getByText("None to decide")).toBeTruthy());
  });
});
