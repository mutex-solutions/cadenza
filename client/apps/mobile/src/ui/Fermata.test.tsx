import { describe, expect, it } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { Fermata } from "./Fermata";
import { screenReaderProblems } from "../test/a11y";

describe("Fermata", () => {
  it("is the Cadenza mark for screen readers", async () => {
    await render(<Fermata />);
    expect(screen.getByRole("image", { name: "Cadenza" })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });
});
