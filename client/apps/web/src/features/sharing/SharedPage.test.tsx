import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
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

async function rowMenu(title: string, item: string) {
  fireEvent.click(await screen.findByRole("button", { name: `More for ${title}` }));
  fireEvent.click(await screen.findByRole("menuitem", { name: item }));
}

afterEach(() => history.replaceState(null, "", "/"));

describe("reporting an accepted copy", () => {
  it("asks first, then sends the reason and the version shown; the copy stays", async () => {
    const { services, f } = withPlan(() => ({ body: {} }));
    renderWith(<SharedPage />, services);
    await rowMenu("Plan", "Report");
    const dialog = screen.getByRole("dialog", { name: "Report “Plan”?" });
    expect(dialog.textContent).toContain("nobody is blocked");
    expect(f.of("POST", REPORT)).toHaveLength(0);
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: " rude " } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Report" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(f.of("POST", REPORT)[0]?.body).toEqual({ reason: "rude", version: 2 });
    expect(services.toaster.getState()?.text).toBe("Reported to the server's admins");
    expect(screen.getByText("Plan")).toBeTruthy();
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
    await rowMenu("Plan", "Report");
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Report" }));
    expect(await screen.findByText(/too old to take reports/)).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
});

describe("public pages somebody told you about", () => {
  const page = shared({ id: "pg1", what: "page", state: "accepted", title: "Price list", version: 3, link: "https://c.test/p/x" });
  const list = (features: string[]) =>
    makeServices({
      "GET /api/v1/version": () => ({ body: { features } }),
      "GET /api/v1/shared": () => ({ body: { items: [page] } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
    });

  it("are asked for and said to be public pages, where the server has them", async () => {
    const { services, f } = list(["give"]);
    renderWith(<SharedPage />, services);
    expect(await screen.findByText("From Mai · public page · version 3")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Price list" }).getAttribute("href")).toBe("https://c.test/p/x");
    expect(f.of("GET", "/api/v1/shared")[0]?.url).toContain("pages=true");
  });

  it("are not asked for on an older server", async () => {
    const { services, f } = list([]);
    renderWith(<SharedPage />, services);
    await screen.findByText("From Mai · public page · version 3");
    expect(f.of("GET", "/api/v1/shared")[0]?.url).not.toContain("pages");
  });
});

describe("removing an accepted copy", () => {
  const removable = (more: Parameters<typeof makeServices>[0] = {}, features = ["remove-received"]) => {
    let items = [PLAN];
    return makeServices({
      "GET /api/v1/version": () => ({ body: { features } }),
      "GET /api/v1/shared": () => ({ body: { items } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
      "DELETE /api/v1/shared/c2": () => ((items = []), { body: {} }),
      "POST /api/v1/shared/c2/undo": () => ((items = [PLAN]), { body: PLAN }),
      ...more,
    });
  };

  it("goes at once from its row, and Undo brings it back", async () => {
    const { services } = removable();
    renderWith(<SharedPage />, services);
    await rowMenu("Plan", "Remove from my library");
    expect(await screen.findByText("Nothing shared with you yet.")).toBeTruthy();
    expect(services.toaster.getState()?.text).toBe("Removed “Plan” from your library");
    services.toaster.undo();
    expect(await screen.findByText("Plan")).toBeTruthy();
  });

  it("asks first when a copy's own page links here: an address alone removes nothing", async () => {
    history.replaceState(null, "", "/shared?remove=c2");
    const { services, f } = removable();
    renderWith(<SharedPage />, services);
    const dialog = await screen.findByRole("dialog", { name: "Remove “Plan” from your library?" });
    expect(location.pathname + location.search).toBe("/shared");
    expect(dialog.textContent).toContain("The sender isn't told");
    expect(f.of("DELETE", "/api/v1/shared/c2")).toHaveLength(0);
    fireEvent.click(within(dialog).getByRole("button", { name: "Remove from my library" }));
    expect(await screen.findByText("Nothing shared with you yet.")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(f.of("DELETE", "/api/v1/shared/c2")).toHaveLength(1);
  });

  it("asks also about a copy the list leaves out, by its title alone", async () => {
    history.replaceState(null, "", "/shared?remove=c_old");
    const { services, f } = removable({ "GET /api/v1/shared/c_old/title": () => ({ body: { title: "Old plan" } }) });
    renderWith(<SharedPage />, services);
    expect(await screen.findByRole("dialog", { name: "Remove “Old plan” from your library?" })).toBeTruthy();
    expect(f.of("GET", "/api/v1/shared/c_old")).toHaveLength(0);
  });

  it("keeps the question open when removing failed, and says why", async () => {
    history.replaceState(null, "", "/shared?remove=c2");
    const { services } = removable({
      "DELETE /api/v1/shared/c2": () => ({ status: 500, body: { error: { kind: "internal", message: "try later" } } }),
    });
    renderWith(<SharedPage />, services);
    const dialog = await screen.findByRole("dialog", { name: "Remove “Plan” from your library?" });
    fireEvent.click(within(dialog).getByRole("button", { name: "Remove from my library" }));
    expect(await within(dialog).findByText(/try later/i)).toBeTruthy();
    expect(services.toaster.getState()).toBeNull();
  });

  it("takes away the Undo of the answer when the copy it is about is removed", async () => {
    let items = [shared({ id: "c2" })];
    const { services } = removable({
      "GET /api/v1/shared": () => ({ body: { items } }),
      "POST /api/v1/shared/c2/decide": () => ((items = [PLAN]), { body: PLAN }),
      "DELETE /api/v1/shared/c2": () => ((items = []), { body: {} }),
    });
    renderWith(<SharedPage />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Accept this time" }));
    expect(await screen.findByText("Answered.")).toBeTruthy();
    await rowMenu("Plan", "Remove from my library");
    expect(await screen.findByText("Nothing shared with you yet.")).toBeTruthy();
    expect(screen.queryByText("Answered.")).toBeNull();
  });

  it("keeps the person chosen meanwhile when Undo loads the list again", async () => {
    const budget = shared({ id: "c3", state: "accepted", title: "Budget", from: { ...PLAN.from, id: "o_bao", name: "Bao" } });
    const { services, f } = removable({ "GET /api/v1/shared": () => ({ body: { items: [PLAN, budget] } }) });
    const lists = () => f.of("GET", "/api/v1/shared").map((c) => c.url.split("?")[1]);
    renderWith(<SharedPage />, services);
    await rowMenu("Plan", "Remove from my library");
    await waitFor(() => expect(services.toaster.getState()?.undo).toBeTruthy());
    await rowMenu("Budget", "Only from Bao");
    await waitFor(() => expect(lists().at(-1)).toBe("from=o_bao"));
    const before = lists().length;
    services.toaster.undo();
    await waitFor(() => expect(lists().length).toBeGreaterThan(before));
    expect(lists().at(-1)).toBe("from=o_bao");
  });

  it("says so when the copy isn't in the library any more", async () => {
    history.replaceState(null, "", "/shared?remove=c_gone");
    renderWith(
      <SharedPage />,
      removable({ "GET /api/v1/shared/c_gone/title": () => ({ status: 404, body: { error: { kind: "not_found", message: "gone" } } }) })
        .services,
    );
    expect(await screen.findByText("This isn't in your library any more")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("isn't offered by an older server", async () => {
    const { services, f } = removable({}, []);
    renderWith(<SharedPage />, services);
    fireEvent.click(await screen.findByRole("button", { name: "More for Plan" }));
    // One answer says whether a row can be removed and whether there are pages to list.
    await waitFor(() => expect(f.of("GET", "/api/v1/version").length).toBeGreaterThan(0));
    await act(async () => undefined);
    expect(screen.getByRole("menuitem", { name: "Report" })).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: "Remove from my library" })).toBeNull();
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
    expect(await screen.findByText("Plan")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Decline" }));
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/shared/c1/undo")).toHaveLength(1));
    await rowMenu("Plan", "Only from Mai");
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
    expect(await screen.findByText("Plan")).toBeTruthy();
    expect(screen.queryByText("Shared down.")).toBeNull();
    expect(screen.queryByText("Nothing shared with you yet.")).toBeNull();
  });

  it("lists what arrives, and drops what goes, while the page is open", async () => {
    let items = [shared({ id: "c1", state: "accepted", title: "Plan" })];
    const { services } = makeServices({
      "GET /api/v1/shared": () => ({ body: { items } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
    });
    let tell: (e?: { seq: number; kind: string; at: number }) => void = () => {};
    services.onChange = (f) => ((tell = f), () => undefined);
    renderWith(<SharedPage />, services);
    expect(await screen.findByText("Plan")).toBeTruthy();
    items = [...items, shared({ id: "c2", state: "accepted", title: "Budget" })];
    tell({ seq: 1, kind: "copy.shared", at: 1 });
    expect(await screen.findByText("Budget")).toBeTruthy();
    items = items.slice(1);
    tell({ seq: 2, kind: "copy.taken_back", at: 1 });
    await waitFor(() => expect(screen.queryByText("Plan")).toBeNull());
  });
});

describe("artifacts opened to you", () => {
  const plan = shared({ id: "t1", what: "original", kind: "canvas", role: "view", state: "accepted", title: "Trip" });
  const invited = shared({ id: "t2", what: "original", kind: "canvas", role: "edit" });
  const list = (features: string[]) => {
    const made = makeServices({
      "GET /api/v1/version": () => ({ body: { features } }),
      "GET /api/v1/shared": () => ({ body: { items: features.length ? [plan, PLAN, invited] : [PLAN] } }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [] } }),
      "POST /api/v1/shared/t2/decide": () => ({ body: { ...invited, state: "accepted", title: "Budget" } }),
    });
    heardFeatures(made.services.client, features);
    return made;
  };

  it("stand beside copies, each saying which it is; accepting one has no Undo", async () => {
    const { services } = list(["share"]);
    renderWith(<SharedPage />, services);
    expect(await screen.findByText("From Mai · can view")).toBeTruthy();
    expect(screen.getByText("Copy from Mai · version 2")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Accept this time" }));
    await waitFor(() => expect(services.toaster.getState()?.text).toMatch(/^Accepted/));
    expect(services.toaster.getState()?.undo).toBeUndefined();
    expect(screen.queryByText("Answered.")).toBeNull();
  });

  it("change nothing on an older server", async () => {
    const { services, f } = list([]);
    renderWith(<SharedPage />, services);
    expect(await screen.findByText("From Mai · version 2")).toBeTruthy();
    expect(f.of("GET", "/api/v1/shared")[0]?.url).not.toContain("original");
  });
});
