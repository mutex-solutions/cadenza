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

  it("leaves a report about you to another admin", async () => {
    const { services } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports: [{ ...summary, own: true, reporter: "", reason: "" }] } }),
    });
    renderWith(<Reports />, services);
    expect(await screen.findByText(/This is about you, so another admin handles it/)).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Open" })).toBeNull();
  });

  it("says nothing about the copy since when the server doesn't say", async () => {
    const { services } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports: [summary] } }),
      "GET /api/v1/admin/reports/rp_1": () => ({ body: { ...summary, snapshot: "snap" } }),
    });
    renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText("snap")).toBeTruthy();
    expect(screen.queryByText(/The copy is|after the report/)).toBeNull();
  });

  it("says since when the copy held what was reported, and nothing for reports from older servers", async () => {
    let kept = {};
    const { services } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports: [summary] } }),
      "GET /api/v1/admin/reports/rp_1": () => ({ body: { ...summary, snapshot: "snap", ...kept } }),
    });
    const old = renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    await screen.findByText("snap");
    expect(screen.queryByText(/The copy has shown this/)).toBeNull();
    old.unmount();
    kept = { shown_at: new Date(2026, 11, 12, 9, 5).getTime(), seen_version: 2 };
    renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText("The copy has shown this since 12 Dec 2026, 09:05. The reporter had version 2 open.")).toBeTruthy();
  });

  it("closes a reported artifact to other people, and says what that does", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports: [summary] } }),
      "GET /api/v1/admin/reports/rp_1": () => ({
        body: { ...summary, snapshot: "snap", artifact: true, copy_state: "same", shown_at: new Date(2026, 11, 12, 9, 5).getTime() },
      }),
      "POST /api/v1/admin/reports/rp_1/resolve": () => ({ body: {} }),
    });
    renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText("The artifact has shown this since 12 Dec 2026, 09:05.")).toBeTruthy();
    expect(screen.getByText("The artifact still has the reported version.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Take down the page" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Take it down" }));
    const confirm = screen.getByRole("dialog", { name: "Take it down?" });
    expect(
      within(confirm).getByText(/opens only for its owner. Its public pages and copies by link on this server close too/),
    ).toBeTruthy();
    fireEvent.click(within(confirm).getByRole("button", { name: "Take it down" }));
    expect(await screen.findByText("Taken down")).toBeTruthy();
    expect(f.of("POST", "/api/v1/admin/reports/rp_1/resolve")[0]?.body).toEqual({ action: "removed" });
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
    fireEvent.click(screen.getByRole("button", { name: "Take down the page" }));
    const confirm = screen.getByRole("dialog", { name: "Take down the page?" });
    expect(confirm.textContent).toContain("A copy someone already saved to their library stays there.");
    fireEvent.click(within(confirm).getByRole("button", { name: "Cancel" }));
    expect(f.of("POST", "/api/v1/admin/reports/rp_1/resolve")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Take down the page" }));
    fireEvent.click(
      within(screen.getByRole("dialog", { name: "Take down the page?" })).getByRole("button", { name: "Take down the page" }),
    );
    expect(await screen.findByText("Still open.")).toBeTruthy();
    fireEvent.click(
      within(screen.getByRole("dialog", { name: "Take down the page?" })).getByRole("button", { name: "Take down the page" }),
    );
    expect(await screen.findByText("Page taken down")).toBeTruthy();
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

  it.each([
    ["same", undefined, /still as it was reported/],
    ["gone", undefined, /The copy is gone/],
    ["changed", "Free prizes, version 2", /This is the copy now/],
    ["changed", "snap", /This text is the same, but its files or templates may be different/],
  ])("says what became of the copy since the report: %s, %s", async (copy_state, copy_now, words) => {
    const { services } = makeServices({
      "GET /api/v1/admin/reports": () => ({ body: { reports: [summary] } }),
      "GET /api/v1/admin/reports/rp_1": () => ({ body: { ...summary, snapshot: "snap", copy_state, copy_now } }),
    });
    renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText(words)).toBeTruthy();
    expect(screen.getAllByText("snap")).toHaveLength(1);
    if (copy_now && copy_now !== "snap") expect(screen.getByText(copy_now)).toBeTruthy();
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
