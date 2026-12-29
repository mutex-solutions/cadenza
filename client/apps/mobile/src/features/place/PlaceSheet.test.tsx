import { beforeEach, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { fakeShell, inApp, renderInApp } from "../../test/artifact";
import { PlaceSheet } from "./PlaceSheet";

jest.mock("../../native/newPlace", () => ({ placeAnswered: jest.fn(async () => undefined) }));
jest.mock("../../native/notePrefs", () => ({ notePrefs: { setFlag: jest.fn() } }));

const onPlace = jest.fn();
beforeEach(() => void onPlace.mockClear());

/** The sheet with these signed in. */
const withSources = (...names: string[]) => {
  const list = names.map((name, i) => ({ id: name, name, url: `http://${name}.test`, addedAt: i }));
  const conns = Object.fromEntries(list.map((s) => [s.id, { source: s, signedIn: true }]));
  return [
    <PlaceSheet key="place" visible onClose={jest.fn()} onPlace={onPlace} />,
    { shell: fakeShell({ sources: { list, conns } as never }) },
  ] as const;
};
const nothingGoes = async () => {
  expect(screen.getByTestId("place-go")).toBeDisabled();
  await fireEvent.press(screen.getByTestId("place-go"));
  expect(onPlace).not.toHaveBeenCalled();
};

it("asks again after the source picked signed out, also when it is back", async () => {
  const view = await renderInApp(...withSources("Home", "Studio"));
  expect(screen.queryByText("Choose a server.")).toBeNull();
  await fireEvent.press(screen.getByRole("radio", { name: "Studio" }));
  await view.rerender(inApp(...withSources("Home")));
  expect(screen.getByText("Choose a server.")).toBeTruthy();
  await nothingGoes();
  await view.rerender(inApp(...withSources("Home", "Studio")));
  expect(screen.getByRole("radio", { name: "Studio" })).not.toBeChecked();
  await nothingGoes();
  await fireEvent.press(screen.getByRole("radio", { name: "Home" }));
  await fireEvent.press(screen.getByTestId("place-go"));
  expect(onPlace).toHaveBeenCalledWith("Home");
});

it("takes the one left for nobody who had not picked yet", async () => {
  const view = await renderInApp(...withSources("Home", "Studio"));
  await view.rerender(inApp(...withSources("Home")));
  expect(screen.getByRole("radio", { name: "Home" })).not.toBeChecked();
  await nothingGoes();
});

it("keeps the only source there was when another comes before it", async () => {
  const view = await renderInApp(...withSources("Studio"));
  await view.rerender(inApp(...withSources("Home", "Studio")));
  expect(screen.getByRole("radio", { name: "Studio" })).toBeChecked();
  await fireEvent.press(screen.getByTestId("place-go"));
  expect(onPlace).toHaveBeenCalledWith("Studio");
});
