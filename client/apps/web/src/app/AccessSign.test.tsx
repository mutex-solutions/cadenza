import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { AccessSign } from "./AccessSign.tsx";

it("draws a person for only you, another sign for agents, and names it where the words don't say agents", () => {
  const drawn = (words: string) => render(<AccessSign words={words} size={16} />).container.innerHTML;
  const me = drawn("Only you");
  expect(drawn("Hidden from agents")).toBe(me);
  expect(screen.queryByRole("img")).toBeNull();
  expect(drawn("Agents see the title")).not.toBe(me);
  expect(screen.queryByRole("img")).toBeNull();
  drawn("Access level");
  expect(screen.getByRole("img", { name: "Agents allowed" })).toBeTruthy();
});
