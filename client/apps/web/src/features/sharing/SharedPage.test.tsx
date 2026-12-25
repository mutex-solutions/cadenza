import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { shared } from "./fixtures.ts";
import SharedPage from "./SharedPage.tsx";

const PLAN = shared({ id: "c2", state: "accepted", title: "Plan", version: 2 });
const withPlan = (report: () => { status?: number; body: unknown }) =>
  makeServices({
    "GET /api/v1/shared": () => ({ body: { items: [PLAN] } }),
    "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
    "POST /api/v1/shared/c2/report": report,
  });
const REPORT = "/api/v1/shared/c2/report";

afterEach(() => history.replaceState(null, "", "/"));

describe("reporting an accepted copy", () => {
  it("asks first, then sends the reason and the version shown; the copy stays", async () => {
    const { services, f } = withPlan(() => ({ body: {} }));
    renderWith(<SharedPage />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Report Plan" }));
    const dialog = screen.getByRole("dialog", { name: "Report “Plan”?" });
    expect(dialog.textContent).toContain("nobody is blocked");
    expect(f.of("POST", REPORT)).toHaveLength(0);
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: " rude " } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Report" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(f.of("POST", REPORT)[0]?.body).toEqual({ reason: "rude", version: 2 });
    expect(services.toaster.getState()?.text).toBe("Reported to the server's admins");
    expect(screen.getByText(/Plan · from Mai/)).toBeTruthy();
  });

  it("opens from a copy's own page with the version that page showed, once", async () => {
    history.replaceState(null, "", "/shared?report=c2&version=1");
    const { services, f } = withPlan(() => ({ body: {} }));
    renderWith(<SharedPage />, services);
    const dialog = await screen.findByRole("dialog", { name: "Report “Plan”?" });
    expect(location.pathname + location.search).toBe("/shared");
    fireEvent.click(within(dialog).getByRole("button", { name: "Report" }));
    await waitFor(() => expect(f.of("POST", REPORT)[0]?.body).toEqual({ reason: "", version: 1 }));
  });

  it("says that a copy its page links to is gone, instead of asking about “Untitled”", async () => {
    history.replaceState(null, "", "/shared?report=c_gone&version=1");
    const { services } = withPlan(() => ({ body: {} }));
    renderWith(<SharedPage />, services);
    expect(await screen.findByText("This copy is no longer shared with you, so it can't be reported.")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the dialog and says so when the server is too old to take reports", async () => {
    const { services } = withPlan(() => ({
      status: 404,
      body: { error: { kind: "not_found", message: "no such API call: POST " + REPORT } },
    }));
    renderWith(<SharedPage />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Report Plan" }));
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Report" }));
    expect(await screen.findByText(/too old to take reports/)).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
});

describe("SharedPage", () => {
  it("lists requests and copies, filters by person, and undoes an answer", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/shared": () => ({ body: { items: [shared(), shared({ id: "c2", state: "accepted", title: "Plan", version: 1 })] } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
      "POST /api/v1/shared/c1/decide": () => ({ body: shared({ state: "declined" }) }),
      "POST /api/v1/shared/c1/undo": () => ({ body: shared() }),
    });
    renderWith(<SharedPage />, services);
    expect(await screen.findByText(/Plan · from Mai/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Decline" }));
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/shared/c1/undo")).toHaveLength(1));
    fireEvent.click(screen.getByRole("button", { name: "Only from Mai" }));
    await waitFor(() => expect(f.calls.some((c) => c.url.includes("from=o_mai"))).toBe(true));
  });

  it("shows an error (not the empty state) on a failed load and clears it after retry", async () => {
    let fail = true;
    const { services } = makeServices({
      "GET /api/v1/shared": () =>
        fail
          ? { status: 500, body: { error: { kind: "internal", message: "shared down" } } }
          : { body: { items: [shared({ state: "accepted", title: "Plan", version: 1 })] } },
      "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
    });
    renderWith(<SharedPage />, services);
    expect(await screen.findByText("Shared down.")).toBeTruthy();
    expect(screen.queryByText("Nothing shared with you yet.")).toBeNull();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText(/Plan · from Mai/)).toBeTruthy();
    expect(screen.queryByText("Shared down.")).toBeNull();
    expect(screen.queryByText("Nothing shared with you yet.")).toBeNull();
  });
});
