import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { Reports } from "./Reports.tsx";

const summary = {
  id: "rp_1",
  kind: "copy",
  title: "Public page “Free crypto airdrop”",
  reason: "phishing",
  reporter: "a visitor",
  account_id: "o_3",
  account_name: "Alex Le",
  status: "open",
  created_at: Date.now() - 3_600_000,
};

describe("Reports", () => {
  it("opens a report's snapshot and suspends the owner", async () => {
    let reports = [summary];
    const { services, f } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports } }),
      "GET /api/v1/admin/reports/rp_1": () => ({
        body: { ...summary, handled_by: "Long", snapshot: "Connect your wallet to claim 500 tokens" },
      }),
      "POST /api/v1/admin/reports/rp_1/resolve": () => {
        reports = [];
        return { body: {} };
      },
    });
    renderWith(<Reports />, services);
    expect(await screen.findByText("1 open")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Open" }));
    expect(await screen.findByText(/Connect your wallet/)).toBeTruthy();
    expect(screen.getByText(/You see only this snapshot, not their other content/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Suspend Alex" }));
    const confirm = screen.getByRole("dialog", { name: "Suspend Alex?" });
    expect(f.of("POST", "/api/v1/admin/reports/rp_1/resolve")).toHaveLength(0);
    fireEvent.click(within(confirm).getByRole("button", { name: "Suspend Alex" }));
    expect(await screen.findByText("Account suspended")).toBeTruthy();
    expect(f.of("POST", "/api/v1/admin/reports/rp_1/resolve")[0]?.body).toEqual({ action: "suspended" });
    expect(await screen.findByText("None open")).toBeTruthy();
  });

  it("says when the copy changed or is gone since the report, and nothing when an older server doesn't say", async () => {
    let since: string | undefined = "changed";
    const { services } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports: [summary] } }),
      "GET /api/v1/admin/reports/rp_1": () => ({ body: { ...summary, snapshot: "snap", since } }),
    });
    const first = renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText("The sender changed this copy after the report. Below is what was reported.")).toBeTruthy();
    first.unmount();

    since = "gone";
    const second = renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText("This copy is no longer shared. Below is what was reported.")).toBeTruthy();
    second.unmount();

    since = undefined;
    renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText("snap")).toBeTruthy();
    expect(screen.queryByText(/Below is what was reported/)).toBeNull();
  });

  it("asks before removing the page, and keeps the error if it fails", async () => {
    let calls = 0;
    const { services, f } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports: [summary] } }),
      "GET /api/v1/admin/reports/rp_1": () => ({ body: { ...summary, snapshot: "snap" } }),
      "POST /api/v1/admin/reports/rp_1/resolve": () => {
        calls += 1;
        return calls === 1 ? { status: 500, body: { error: { kind: "internal", message: "still open" } } } : { body: {} };
      },
    });
    renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    await screen.findByText("snap");
    fireEvent.click(screen.getByRole("button", { name: "Remove the page" }));
    const confirm = screen.getByRole("dialog", { name: "Remove the page?" });
    expect(confirm.textContent).toContain("A copy someone already saved to their library stays there.");
    fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
    expect(f.of("POST", "/api/v1/admin/reports/rp_1/resolve")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Remove the page" }));
    fireEvent.click(within(screen.getByRole("dialog", { name: "Remove the page?" })).getByRole("button", { name: "Remove the page" }));
    expect(await screen.findByText("Still open.")).toBeTruthy();
    fireEvent.click(within(screen.getByRole("dialog", { name: "Remove the page?" })).getByRole("button", { name: "Remove the page" }));
    expect(await screen.findByText("Page removed")).toBeTruthy();
  });

  it("shows a retryable error instead of None open when reports fail to load", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /api/v1/admin/reports": () =>
        fail ? { status: 500, body: { error: { kind: "internal", message: "reports down" } } } : { body: { reports: [] } },
    });
    renderWith(<Reports />, services);
    expect(await screen.findByText("Reports down.")).toBeTruthy();
    expect(screen.queryByText("None open")).toBeNull();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.getByText("None open")).toBeTruthy());
  });

  it("says when another admin handles the report", async () => {
    const { services } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports: [summary] } }),
      "GET /api/v1/admin/reports/rp_1": () => ({
        status: 403,
        body: { error: { kind: "forbidden", message: "another admin is handling this report" } },
      }),
    });
    renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText("Another admin is handling this report.")).toBeTruthy();
  });
});
