import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ASK_AGAIN, placeOfSource } from "../../lib/newPlace";
import { savePlace, useSavedPlace } from "../../native/newPlace";
import { screenReaderProblems } from "../../test/a11y";
import { aSource, shellOf } from "../../test/shellSources";
import { NewPlaceSection } from "./NewPlaceSection";

jest.mock("../../native/newPlace", () => ({ useSavedPlace: jest.fn(), savePlace: jest.fn(async () => undefined) }));

const HOME = aSource("https://home.test", "Home");
const WORK = aSource("https://work.test", "Work");
const LAB = aSource("https://lab.test", "Lab");

async function show(saved: string, signedIn: string[]) {
  jest.mocked(useSavedPlace).mockReturnValue(saved);
  const s = shellOf([HOME, WORK, LAB], { signedIn });
  await render(<NewPlaceSection />, { wrapper: s.Wrapper });
  return s;
}
const choices = () => screen.getAllByRole("radio").map((r) => [r.props.accessibilityLabel, r.props.accessibilityState.checked]);

beforeEach(() => {
  jest.mocked(savePlace).mockClear();
});

describe("Settings → New notes and uploads", () => {
  it("asks every time until a source is chosen, and back", async () => {
    await show("", [HOME.id, WORK.id]);
    expect(screen.getByRole("header", { name: "New notes and uploads" })).toBeTruthy();
    expect(choices()).toEqual([
      ["Ask every time", true],
      ["Home", false],
      ["Work", false],
    ]);
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    expect(savePlace).toHaveBeenLastCalledWith(placeOfSource(WORK.id));
    expect(screen.getByRole("radio", { name: "Work" })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: "Ask every time" }));
    expect(savePlace).toHaveBeenLastCalledWith("");
    expect(screen.getByRole("radio", { name: "Ask every time" })).toBeChecked();
  });

  it("says why the phone asks while the chosen source is signed out", async () => {
    await show(placeOfSource(LAB.id), [HOME.id]);
    expect(choices()).toEqual([
      ["Ask every time", false],
      ["Home", false],
      ["Lab, Signed out. The phone asks until you sign in again.", true],
    ]);
    expect(screen.queryByText(/With only one source/)).toBeNull();
  });

  it("says that one source needs no question", async () => {
    await show("", [HOME.id]);
    expect(
      screen.getByText("With only one source signed in, uploads go there. For a note the phone asks whether it stays on this phone only."),
    ).toBeTruthy();
  });

  it("doesn't say one source needs no question while the phone is to ask again", async () => {
    await show(ASK_AGAIN, [HOME.id]);
    expect(screen.getByRole("radio", { name: "Ask every time" })).toBeChecked();
    expect(screen.queryByText(/With only one source/)).toBeNull();
  });

  it("goes back to the choice that is kept when the new one can't be saved", async () => {
    const s = await show("", [HOME.id, WORK.id]);
    jest.mocked(savePlace).mockRejectedValueOnce(new Error("locked"));
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    await waitFor(() => expect(screen.getByRole("radio", { name: "Ask every time" })).toBeChecked());
    expect(s.shell.toast).toHaveBeenCalled();
  });
});
