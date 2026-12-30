// Distinct buttons to sign back in to sources with the same name.
import { it, expect } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { SignedOut } from "./SignedOut";
it("names the addresses on sign-in buttons", async () => {
  const sources = ["a", "b"].map((id) => ({ id, name: "Home", host: `${id}.test:9010` }));
  await render(<SignedOut sources={sources} onSignIn={() => {}} />);
  expect(screen.getByRole("button", { name: /Home.*a.test:9010/ })).toBeTruthy();
});
