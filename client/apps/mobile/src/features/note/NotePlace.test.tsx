// The current destination and the other choices for a new note.
import { expect, it } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { moveSource } from "@cadenza/app-state";
import { aSource, shellOf } from "../../test/shellSources";
import { NotePlace } from "./NotePlace";

it("keeps the moved address in the closed and open picker without changing the chosen id", async () => {
  const one = aSource("https://home.test:8080", "Home");
  const two = moveSource(aSource("https://home.test:8081", "Home"), "https://home.test:9090");
  const { Wrapper, shell } = shellOf([one, two], { signedIn: [one.id, two.id] });
  await render(<NotePlace place={two.id} name={two.name} empty disabled={false} />, { wrapper: Wrapper });
  const button = screen.getByTestId("note-place");
  expect(button.props.accessibilityLabel).toContain("home.test:9090");
  expect(screen.getByText(/home.test:9090/)).toBeTruthy();
  await fireEvent.press(button);
  expect(screen.getByRole("radio", { name: "Home, home.test:9090" })).toBeChecked();
  await fireEvent.press(screen.getByRole("radio", { name: "Home, home.test:8080" }));
  expect(shell.nav).toHaveBeenCalledWith({ type: "replace", screen: { name: "canvas", source: one.id } });
});

it("tells a choice apart from a signed-out source of the same name", async () => {
  const [home, out, work] = [
    aSource("https://home.test:8080", "Home"),
    aSource("https://home.test:9090", "Home"),
    aSource("https://work.test", "Work"),
  ];
  const { Wrapper } = shellOf([home, out, work], { signedIn: [home.id, work.id] });
  await render(<NotePlace place={home.id} name={home.name} empty disabled={false} />, { wrapper: Wrapper });
  await fireEvent.press(screen.getByTestId("note-place"));
  expect(screen.getByRole("radio", { name: "Home, home.test:8080" })).toBeChecked();
  expect(screen.queryByRole("radio", { name: /9090/ })).toBeNull();
});
