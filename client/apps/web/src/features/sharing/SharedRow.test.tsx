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

  it("calls a page that was closed so", () => {
    render(<SharedRow item={shared({ state: "accepted", what: "page" })} onFilter={vi.fn()} onReport={vi.fn()} />);
    expect(screen.getByText("Public page closed")).toBeTruthy();
    expect(screen.queryByText("Untitled")).toBeNull();
  });
});
