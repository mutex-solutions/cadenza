import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";
import { foldedPref, groupByPref } from "../../app/prefs.ts";
import type { LibraryItem } from "@cadenza/app-transport/api";
import LibraryPage from "./LibraryPage.tsx";
import { loadLate } from "./lazy.tsx";
import { Sidebar } from "./Sidebar.tsx";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";

const NOW = Date.now();
const rows = () => screen.getAllByRole("link", { name: /^Artifact/ }).map((l) => l.dataset.row);

function setup(items: LibraryItem[]) {
  const server = { items };
  const { services } = makeServices({ "GET /api/v1/library": () => libPage(server.items) });
  return { server, services, reload: () => act(() => services.library.reload()) };
}

// It loads once the first screen shows, which the sidebar alone never says: it would wait the four seconds for a server that is away.
beforeAll(async () => void (await loadLate()));
beforeEach(() => {
  history.replaceState(null, "", "/");
  localStorage.clear();
  foldedPref.set("");
  groupByPref.set("client");
});

describe("the New button", () => {
  it("keeps new artifacts out of the list until you ask, then shows them on top and goes there", async () => {
    const t = setup([libItem("t2", { updated_at: NOW - 2 }), libItem("t1", { updated_at: NOW - 3 })]);
    renderWith(<LibraryPage />, t.services);
    await screen.findByRole("link", { name: /^Artifact t1/ });
    t.server.items = [libItem("t9", { updated_at: NOW }), libItem("t1", { updated_at: NOW - 1 }), libItem("t2", { updated_at: NOW - 2 })];
    await t.reload();
    expect(rows()).toEqual(["t2", "t1"]);
    const button = await screen.findByRole("button", { name: "1 new artifact. Show it." });
    expect(button.textContent).toBe("1 new · Show");
    fireEvent.click(button);
    expect(rows()).toEqual(["t9", "t1", "t2"]);
    await waitFor(() => expect(document.activeElement?.getAttribute("data-row")).toBe("t9"));
    expect(screen.queryByRole("button", { name: /new artifact/ })).toBeNull();
  });

  it("goes to the newest one also in a group you folded, which stays folded", async () => {
    const t = setup([libItem("t1")]);
    renderWith(<LibraryPage />, t.services);
    await screen.findByRole("link", { name: /^Artifact t1/ });
    const heading = () => screen.getByRole("button", { name: /^vm0/ });
    fireEvent.click(heading());
    t.server.items = [libItem("t9", { updated_at: NOW }), libItem("t8", { updated_at: NOW - 1 }), libItem("t1")];
    await t.reload();
    fireEvent.click(await screen.findByRole("button", { name: /^2 new artifacts/ }));
    await waitFor(() => expect(document.activeElement?.getAttribute("data-row")).toBe("t9"));
    expect(rows()).toEqual(["t9"]);
    expect(heading().getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(heading());
    fireEvent.click(heading());
    expect(screen.queryByRole("link", { name: /^Artifact/ })).toBeNull();
  });

  it("is in the sidebar too", async () => {
    const t = setup([libItem("t1")]);
    renderWith(<Sidebar currentId="t1" />, t.services);
    await screen.findByRole("link", { name: /^Artifact t1/ });
    t.server.items = [libItem("t9", { updated_at: NOW }), libItem("t8", { updated_at: NOW }), libItem("t1")];
    await t.reload();
    expect((await screen.findByRole("button", { name: "2 new artifacts. Show them." })).textContent).toBe("2 new · Show");
  });
});
