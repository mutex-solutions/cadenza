import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { arrivals, NewPill } from "./NewPill.tsx";
import { libItem } from "../../app/test/helpers.tsx";

const old = libItem("t1", { updated_at: 1_000 });
const fresh = libItem("t9", { updated_at: 2_000 });
const older = libItem("t0", { updated_at: 500 });

function scrollTo(y: number) {
  Object.defineProperty(window, "scrollY", { value: y, configurable: true });
}

afterEach(() => scrollTo(0));

describe("arrivals", () => {
  it("counts only artifacts newer than any seen, not an older page", () => {
    expect(arrivals(new Set(["t1"]), old.updated_at, [fresh, old, older])).toEqual(["t9"]);
  });
});

describe("NewPill", () => {
  it("says how many arrived while scrolled down, and brings the newest into view on click", () => {
    const { rerender } = render(<NewPill items={[old]} />);
    scrollTo(600);
    rerender(<NewPill items={[fresh, old]} />);
    const pill = screen.getByRole("button", { name: "1 new artifact" });
    const row = document.createElement("a");
    row.dataset.row = "t9";
    row.scrollIntoView = vi.fn();
    document.body.append(row);
    fireEvent.click(pill);
    expect(row.scrollIntoView).toHaveBeenCalled();
    row.remove();
    expect(screen.queryByRole("button", { name: /new artifact/ })).toBeNull();
  });

  it("stays away at the top of the list, where the new row shows", () => {
    const { rerender } = render(<NewPill items={[old]} />);
    rerender(<NewPill items={[fresh, old]} />);
    expect(screen.queryByRole("button", { name: /new artifact/ })).toBeNull();
  });
});
