import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { SigninFailed } from "./SigninFailed.tsx";

const said = (code: string) => {
  history.replaceState(null, "", `/signin?error=${code}`);
  render(<SigninFailed onStay={() => {}} />);
  return screen.getByRole("alert").textContent;
};

it("says only to try again under its title when nothing more is known", () => {
  expect(said("another")).toBe("Try again.");
});

it("says why when the code tells", () => {
  expect(said("sso_failed")).toBe("Company sign-in failed. Try again.");
});
