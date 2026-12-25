import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { shared } from "./fixtures.ts";
import { SharedRow } from "./SharedRow.tsx";

describe("SharedRow", () => {
  it("links the copy and filters by its sender", () => {
    const filter = vi.fn();
    render(
      <SharedRow
        item={shared({ state: "accepted", title: "Plan", version: 2, link: "https://c.test/s/x" })}
        onFilter={filter}
        onReport={vi.fn()}
      />,
    );
    expect(screen.getByRole("link").getAttribute("href")).toBe("https://c.test/s/x");
    fireEvent.click(screen.getByRole("button", { name: "Only from Mai" }));
    expect(filter).toHaveBeenCalledWith("o_mai");
  });
});
