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

describe("ContentReports", () => {
  it("lists reports to decide and takes one down after asking", async () => {
    let reports = [report(), report({ id: "rp_2", status: "rejected" })];
    const { services, f } = makeServices({
      "GET /v1/reports": () => ({ body: { reports } }),
      "POST /v1/reports/rp_1/decide": () => {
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
    expect(f.of("POST", "/v1/reports/rp_1/decide")).toHaveLength(0);
    fireEvent.click(within(confirm).getByRole("button", { name: "Take down" }));
    expect(await screen.findByText("Taken down")).toBeTruthy();
    expect(f.of("POST", "/v1/reports/rp_1/decide")[0]?.body).toEqual({ action: "disable" });
    expect(await screen.findByRole("button", { name: "Restore" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Keep down for good" })).toBeTruthy();
  });

  it("rejects a report without asking, and keeps the server's error", async () => {
    let calls = 0;
    const { services, f } = makeServices({
      "GET /v1/reports": () => ({ body: { reports: [report()] } }),
      "POST /v1/reports/rp_1/decide": () => {
        calls += 1;
        return calls === 1 ? { status: 409, body: { error: { kind: "conflict", message: "decided meanwhile" } } } : { body: report() };
      },
    });
    renderWith(<ContentReports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Nothing to take down" }));
    expect(await screen.findByText("Decided meanwhile.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Nothing to take down" }));
    expect(await screen.findByText("Report rejected")).toBeTruthy();
    expect(f.of("POST", "/v1/reports/rp_1/decide")[1]?.body).toEqual({ action: "reject" });
  });

  it("shows a counter-notice and asks before keeping the content down", async () => {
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
    const { services, f } = makeServices({
      "GET /v1/reports": () => ({ body: { reports: [countered] } }),
      "POST /v1/reports/rp_1/decide": () => ({ body: { ...countered, status: "upheld" } }),
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText(/Counter-notice from Bo/)).toBeTruthy();
    expect(screen.getByText(/“it is mine”/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Keep down for good" }));
    fireEvent.click(
      within(screen.getByRole("dialog", { name: "Keep it down for good?" })).getByRole("button", { name: "Keep down for good" }),
    );
    expect(await screen.findByText("Kept down for good")).toBeTruthy();
    expect(f.of("POST", "/v1/reports/rp_1/decide")[0]?.body).toEqual({ action: "uphold" });
  });

  it("scrolls into view when opened from the email's link", async () => {
    const scrolled: Element[] = [];
    const original = Element.prototype.scrollIntoView;
    Element.prototype.scrollIntoView = function (this: Element) {
      scrolled.push(this);
    };
    history.pushState(null, "", "/settings/reports");
    try {
      const { services } = makeServices({ "GET /v1/reports": () => ({ body: { reports: [] } }) });
      renderWith(<ContentReports />, services);
      expect(await screen.findByText("None to decide")).toBeTruthy();
      expect(scrolled.map((e) => e.id)).toEqual(["set-reports"]);
    } finally {
      Element.prototype.scrollIntoView = original;
      history.pushState(null, "", "/");
    }
  });

  it("shows a retryable error when reports fail to load", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /v1/reports": () =>
        fail ? { status: 500, body: { error: { kind: "internal", message: "reports down" } } } : { body: { reports: [] } },
    });
    renderWith(<ContentReports />, services);
    expect(await screen.findByText("Reports down.")).toBeTruthy();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.getByText("None to decide")).toBeTruthy());
  });
});
