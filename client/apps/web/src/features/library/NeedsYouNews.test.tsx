import { act, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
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
