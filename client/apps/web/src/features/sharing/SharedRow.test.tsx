import { act, fireEvent, screen } from "@testing-library/react";
import { createClient } from "@cadenza/app-transport";
import { readVersion } from "@cadenza/app-state";
import type { ReactElement } from "react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { shared } from "./fixtures.ts";
import { SharedRow } from "./SharedRow.tsx";

const render = (ui: ReactElement) => renderWith(ui, makeServices({}).services);

describe("SharedRow", () => {
  it("links the copy by its title alone and filters by its sender from its menu", () => {
    const filter = vi.fn();
    render(
      <SharedRow
        item={shared({ state: "accepted", title: "Plan", version: 2, link: "https://c.test/s/x" })}
        onFilter={filter}
        onReport={vi.fn()}
      />,
    );
    expect(screen.getByRole("link", { name: "Plan" }).getAttribute("href")).toBe("https://c.test/s/x");
    expect(screen.getByText("From Mai · version 2")).toBeTruthy();
    expect(screen.getAllByRole("button")).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "More for Plan" }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Only from Mai" }));
    expect(filter).toHaveBeenCalledWith("o_mai");
  });

  it("shows only the title when the link is not a copy's page", () => {
    const item = shared({ state: "accepted", title: "Plan", link: "https://c.test/login" });
    render(<SharedRow item={item} onFilter={vi.fn()} onReport={vi.fn()} />);
    expect(screen.getByText("Plan")).toBeTruthy();
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("stops linking to a page once the source says that its pages are elsewhere", async () => {
    const { services } = makeServices({});
    const version = { features: [], links_at: { files: [], pages: ["https://c.test"] } };
    services.client = createClient({ baseUrl: "https://api.c.test", fetch: async () => Response.json(version) });
    const row = (id: string, link: string) => shared({ id, state: "accepted", title: id, link });
    renderWith(
      <>
        <SharedRow item={row("its", "https://c.test/s/x")} onFilter={vi.fn()} onReport={vi.fn()} />
        <SharedRow item={row("other", "https://other.test/s/x")} onFilter={vi.fn()} onReport={vi.fn()} />
      </>,
      services,
    );
    expect(screen.getAllByRole("link")).toHaveLength(2);
    await act(() => readVersion(services.client));
    expect(screen.getAllByRole("link").map((l) => l.textContent)).toEqual(["its"]);
    expect(screen.getByText("other")).toBeTruthy();
  });

  it("opens an artifact itself here, and offers Leave instead of Report and Remove", () => {
    render(
      <SharedRow
        mixed
        item={shared({ id: "t1", what: "original", role: "edit", state: "accepted", title: "Plan" })}
        onFilter={vi.fn()}
        onReport={vi.fn()}
        onRemove={vi.fn()}
      />,
    );
    expect(screen.getByRole("link", { name: "Plan" }).getAttribute("href")).toBe("/a/t1");
    expect(screen.getByText("From Mai · can edit")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "More for Plan" }));
    expect(screen.getAllByRole("menuitem").map((m) => m.textContent)).toEqual(["Only from Mai", "Leave"]);
    fireEvent.click(screen.getByRole("menuitem", { name: "Leave" }));
    expect(location.pathname + location.search).toBe("/a/t1?do=leave");
    history.replaceState(null, "", "/");
  });

  it("calls a page that was closed so", () => {
    render(<SharedRow item={shared({ state: "accepted", what: "page" })} onFilter={vi.fn()} onReport={vi.fn()} />);
    expect(screen.getByText("Public page closed")).toBeTruthy();
    expect(screen.queryByText("Untitled")).toBeNull();
  });
});
