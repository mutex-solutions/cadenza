import { describe, expect, it } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { LibraryHeader } from "./LibraryHeader";
import { screenReaderProblems } from "../../test/a11y";

describe("LibraryHeader", () => {
  it("shows the title and count, read as one header", async () => {
    await render(<LibraryHeader total={12} needsYou={0} />);
    expect(screen.getByRole("header", { name: "Library, 12" })).toBeTruthy();
    expect(screen.getByText("Library")).toBeTruthy();
    expect(screen.getByText("12")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("says how many need you", async () => {
    await render(<LibraryHeader total={12} needsYou={3} />);
    expect(screen.getByRole("header", { name: "Library, 12, 3 need you" })).toBeTruthy();
  });
  it("uses the singular for one", async () => {
    await render(<LibraryHeader total={5} needsYou={1} compact />);
    expect(screen.getByRole("header", { name: "Library, 5, 1 needs you" })).toBeTruthy();
  });
});
