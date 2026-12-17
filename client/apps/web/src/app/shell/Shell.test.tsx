import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ShellErrorBoundary } from "./Shell.tsx";

function Broken(): never {
  throw new Error("Failed to fetch dynamically imported module");
}

describe("ShellErrorBoundary", () => {
  it("shows a reload message instead of a white page when a screen fails to load", () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => undefined);
    render(
      <ShellErrorBoundary resetKey="/settings">
        <Broken />
      </ShellErrorBoundary>,
    );
    expect(screen.getByText("This page didn't load. Check your connection, then reload.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Reload" })).toBeTruthy();
    error.mockRestore();
  });

  it("recovers when the address changes", () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => undefined);
    const { rerender } = render(
      <ShellErrorBoundary resetKey="/settings">
        <Broken />
      </ShellErrorBoundary>,
    );
    expect(screen.getByRole("button", { name: "Reload" })).toBeTruthy();
    rerender(
      <ShellErrorBoundary resetKey="/">
        <p>Library</p>
      </ShellErrorBoundary>,
    );
    expect(screen.getByText("Library")).toBeTruthy();
    error.mockRestore();
  });
});
