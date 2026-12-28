import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { shared } from "./fixtures.ts";
import { SharedRow } from "./SharedRow.tsx";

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
