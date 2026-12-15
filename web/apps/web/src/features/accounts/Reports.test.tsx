import { fireEvent, screen } from "@testing-library/react";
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
      "GET /v1/admin/reports": () => ({ body: { reports } }),
      "GET /v1/admin/reports/rp_1": () => ({
        body: { ...summary, handled_by: "Long", snapshot: "Connect your wallet to claim 500 tokens" },
      }),
      "POST /v1/admin/reports/rp_1/resolve": () => {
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
    expect(await screen.findByText("Account suspended")).toBeTruthy();
    expect(f.of("POST", "/v1/admin/reports/rp_1/resolve")[0]?.body).toEqual({ action: "suspended" });
    expect(await screen.findByText("None open")).toBeTruthy();
  });

  it("says when another admin handles the report", async () => {
    const { services } = makeServices({
      "GET /v1/admin/reports": () => ({ body: { reports: [summary] } }),
      "GET /v1/admin/reports/rp_1": () => ({
        status: 403,
        body: { error: { kind: "forbidden", message: "another admin is handling this report" } },
      }),
    });
    renderWith(<Reports />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Open" }));
    expect(await screen.findByText("another admin is handling this report")).toBeTruthy();
  });
});
