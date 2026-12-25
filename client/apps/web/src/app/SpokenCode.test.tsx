import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { SpokenCode } from "./SpokenCode.tsx";

it("shows a code whole and gives a screen reader its characters one by one", () => {
  render(<SpokenCode code="KQ7-4XM" className="mono" />);
  const shown = screen.getByText("KQ7-4XM");
  expect(shown.className).toBe("mono");
  expect(shown.getAttribute("aria-hidden")).toBe("true");
  const said = screen.getByText("K Q 7, 4 X M");
  expect(said.closest("[aria-hidden]")).toBeNull();
  expect(said.className).toContain("sr-only");
});
