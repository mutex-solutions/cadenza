// What a row of the library says of its artifact.
import { fireEvent, screen } from "@testing-library/react";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";
import LibraryPage from "./LibraryPage.tsx";
import { Sidebar } from "./Sidebar.tsx";
import { loadLate } from "./lazy.tsx";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import "../../app/test/screens.ts";

const routes = {
  "GET /api/v1/library": () => libPage([libItem("t1", { title: "Checkout redesign", needs_you: true, open_questions: 1 }), libItem("t2")]),
  "POST /api/v1/artifacts/t1/star": () => ({ body: {} }),
  "GET /api/v1/shared": () => ({ body: { items: [] } }),
};

beforeAll(async () => void (await loadLate())); // a test here presses the menus at once
beforeEach(() => history.replaceState(null, "", "/"));

describe("library rows (U-31 to U-34)", () => {
  it("says what each artifact is, shows a thumbnail, and who can read your own", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () =>
        libPage([
          libItem("t1", { title: "Checkout", template: "ui-change", posts: 2 } as never),
          libItem("t2", {
            title: "Spec",
            kind: "upload",
            author: "yours",
            files: { count: 1, ext: "pdf", type: "application/pdf", size: 2048, meta: "3 pages" },
            access: { mode: "all", grants: 0 },
            groups: { client: "yours", author: "yours" },
          } as never),
        ]),
    });
    const { container } = renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout/ });
    const said = [...container.querySelectorAll(".facts")].map((e) => e.textContent);
    expect(said[0]).toMatch(/^CodexBefore & after.*· v2/);
    expect(said[1]).toMatch(/^YouPDF.*· 2.0 KB· 3 pages/);
    expect(screen.getByText("All my agents")).toBeTruthy();
    expect(container.querySelector(".thumb.ext b")?.textContent).toBe("PDF");
    expect(screen.queryByText(/still working/)).toBeNull();
  });

  it.each([false, true])("points to mention decisions even on a finished artifact (sidebar: %s)", async (sidebar) => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([libItem("t1", { title: "Plan", status: "ready", needs_you: true, review_mentions: true })]),
    });
    renderWith(sidebar ? <Sidebar /> : <LibraryPage />, services);
    const row = await screen.findByRole("link", { name: /^Plan/ });
    if (sidebar) expect(screen.getByLabelText("1 need you").textContent).toBe("1");
    expect(row.getAttribute("aria-label")).toContain("Review mentions");
    expect(screen.getByRole("button", { name: "Needs you, 1" })).toBeTruthy();
    expect(screen.getByText("Review mentions")).toBeTruthy();
    expect(screen.queryByText(/wants your OK/)).toBeNull();
  });

  it("fits a whole drawing in its thumbnail", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([libItem("t1", { title: "Map", kind: "drawing", thumb_url: "/api/v1/threads/t1/files/abc" })]),
    });
    const { container } = renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Map/ });
    expect(container.querySelector(".thumb.drawing img")).not.toBeNull();
  });

  it("shows an agent's image small, says who can read its work, and that a review wants your OK", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () =>
        libPage([
          libItem("t1", {
            title: "Walk screenshot",
            files: { count: 1, ext: "png", type: "image/png", size: 120000 },
            thumb_url: "/api/v1/threads/t1/files/abc",
            access: { mode: "creator", grants: 0 },
          } as never),
          libItem("t2", { title: "Plan", template: "plan", wants_ok: true, access: { mode: "all", grants: 0 } } as never),
        ]),
    });
    const { container } = renderWith(<LibraryPage />, services);
    expect(await screen.findByText("PNG", { selector: ".type" })).toBeTruthy();
    expect(screen.getByText("· 117 KB")).toBeTruthy();
    expect(container.querySelector(".thumb img")?.getAttribute("src")).toContain("/api/v1/threads/t1/files/abc");
    expect(screen.getByText("Only its agent")).toBeTruthy();
    expect(screen.getByText(/wants your OK/i)).toBeTruthy();
    // The picture's link ran out: the row shows the file's type, not a broken image.
    const img = container.querySelector(".thumb img");
    if (img) fireEvent.error(img);
    expect(container.querySelector(".thumb img")).toBeNull();
    expect(container.querySelector(".thumb.ext b")?.textContent).toBe("PNG");
  });

  it("opens the version a search found its words in", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () =>
        libPage([
          libItem("t1", { title: "Review", found: { in: "text", post: "p_2" } }),
          libItem("t2", { title: "Mooring", found: { in: "answer" } }),
        ]),
    });
    renderWith(<LibraryPage />, services);
    expect((await screen.findByRole("link", { name: /^Review/ })).getAttribute("href")).toBe("/a/t1?post=p_2");
    expect(screen.getByRole("link", { name: /^Mooring/ }).getAttribute("href")).toBe("/a/t2");
  });

  it("without the server, a new search claims nothing about the rows of the one before", async () => {
    let down = false;
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () =>
        down
          ? { status: 503, body: { error: { kind: "internal", message: "down" } } }
          : libPage([libItem("t1", { title: "Bird list", found: { in: "text", post: "p_1" } })]),
    });
    renderWith(<LibraryPage />, services);
    const search = await screen.findByRole("searchbox", { name: "Find an artifact" });
    fireEvent.change(search, { target: { value: "tapir" } });
    expect(await screen.findByText(/ match “tapir”/)).toBeTruthy();
    expect(screen.getByText(/^Found in the text/)).toBeTruthy();
    down = true;
    fireEvent.change(search, { target: { value: "lemur" } });
    expect(await screen.findByText(/Can't reach the server/)).toBeTruthy();
    expect(screen.getByRole("link", { name: /^Bird list/ })).toBeTruthy();
    expect(screen.queryByText(/Found in the text/)).toBeNull();
    expect(screen.queryByText(/ match “lemur”/)).toBeNull();
  });

  it("says where a search found its words, and nothing when the server doesn't say", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () =>
        libPage([
          libItem("t1", {
            title: "Review",
            template: "plan",
            posts: 2,
            found: { in: "text", post: "p_2", page: "risks", page_title: "Risks" },
          }),
          libItem("t2", { title: "Mooring", template: "options", found: { in: "answer" } }),
          libItem("t3", { title: "Older server", template: "research" }),
        ]),
    });
    renderWith(<LibraryPage />, services);
    expect(await screen.findByText("Found on page “Risks”")).toBeTruthy();
    expect(screen.getByText("Found in what you wrote")).toBeTruthy();
    expect(screen.getByText("Notes")).toBeTruthy();
    expect(screen.getByRole("link", { name: /^Review, .*Plan version 2, Found on page “Risks”/ })).toBeTruthy();
  });

  it("says a row is approved once you approved it", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([libItem("t1", { title: "Plan", template: "plan", status: "approved" })]),
    });
    const { container } = renderWith(<LibraryPage />, services);
    expect(await screen.findByRole("link", { name: /^Plan, .*Approved/ })).toBeTruthy();
    expect(container.querySelector(".wait.good")?.textContent).toBe("Approved");
  });
});
