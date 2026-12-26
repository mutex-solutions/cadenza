import { act, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { firstScreenShows } from "../../app/firstScreen.ts";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import { speaks } from "../../app/test/spoken.ts";
import LibraryPage from "./LibraryPage.tsx";
import { Sidebar } from "./Sidebar.tsx";

const NOW = Date.now();
const asks = (id: string, at: number) => libItem(id, { needs_you: true, open_questions: 1, updated_at: NOW + at });
const said = () => [...document.querySelectorAll("p[aria-live=polite]")].map((p) => p.textContent).join("");

async function open(items: LibraryItem[], ui = <LibraryPage />) {
  const server = { items };
  const { services } = makeServices({ "GET /api/v1/library": () => libPage(server.items) });
  renderWith(ui, services);
  await screen.findByRole("link", { name: /^Artifact t1/ });
  // It loads after the first screen, and speaks of what changes from then on.
  firstScreenShows();
  await waitFor(() => expect(document.querySelector("p.sr-only[aria-live=polite]")).toBeTruthy());
  return {
    services,
    show: (...next: LibraryItem[]) => void (server.items = next),
    async now(...next: LibraryItem[]) {
      server.items = next;
      await act(() => services.library.reload());
    },
  };
}

beforeEach(() => history.replaceState(null, "", "/"));

describe("what starts to need you while the library is open", () => {
  it("is said to a screen reader, once, and not for what was there before", async () => {
    const page = await open([libItem("t1", { updated_at: NOW }), asks("t2", -1)]);
    expect(said()).toBe("");
    await page.now(asks("t1", 5), asks("t2", -1));
    expect(said()).toBe("New: Artifact t1 needs you");
    await page.now(asks("t9", 9), asks("t8", 8), asks("t1", 5));
    expect(said()).toBe("New: Artifact t9 and 1 more need you");
    await page.now(asks("t9", 10), asks("t8", 8), asks("t1", 5));
    expect(said()).toBe("New: Artifact t9 and 1 more need you");
  });

  it("is said again when the same artifact asks again after your answer", async () => {
    const page = await open([libItem("t1", { updated_at: NOW })]);
    await page.now(asks("t1", 5));
    await page.now(libItem("t1", { updated_at: NOW + 6 }));
    const line = document.querySelector("p.sr-only[aria-live=polite]")!;
    expect(await speaks(line, () => page.now(asks("t1", 9)))).toBe(true);
    expect(said()).toBe("New: Artifact t1 needs you");
  });

  it("is also a request for access on an older row, which leaves the row's time as it was", async () => {
    const page = await open([libItem("t1", { updated_at: NOW }), libItem("t2", { updated_at: NOW - 50 })]);
    await page.now(libItem("t1", { updated_at: NOW }), asks("t2", -50));
    expect(said()).toBe("New: Artifact t2 needs you");
  });

  it("is not what was there before a first load that failed", async () => {
    let away = true;
    const { services } = makeServices({
      "GET /api/v1/library": () =>
        away ? { status: 500, body: { error: { kind: "internal", message: "Broken" } } } : libPage([asks("t1", -9)]),
    });
    renderWith(<LibraryPage />, services);
    await screen.findByText(/^Broken/);
    away = false;
    await act(() => services.library.reload());
    expect(await screen.findByRole("link", { name: /^Artifact t1/ })).toBeTruthy();
    expect(said()).toBe("");
  });

  it("is not older work that a further answer brings, nor what another filter shows", async () => {
    const page = await open([libItem("t1", { updated_at: NOW })]);
    await page.now(libItem("t1", { updated_at: NOW }), asks("t7", -50));
    expect(said()).toBe("");
    page.show(asks("t6", 20));
    await act(async () => page.services.library.setFilters((x) => ({ ...x, need: true })));
    expect(await screen.findByRole("link", { name: /^Artifact t6/ })).toBeTruthy();
    expect(said()).toBe("");
  });

  it("is not the artifact you have open", async () => {
    const page = await open([libItem("t1", { updated_at: NOW })], <Sidebar currentId="t1" />);
    await page.now(asks("t1", 5));
    expect(said()).toBe("");
  });
});
