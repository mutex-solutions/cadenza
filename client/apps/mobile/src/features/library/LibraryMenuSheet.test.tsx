import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { screenReaderProblems } from "../../test/a11y";
import { aSource, shellOf } from "../../test/shellSources";
import { textAt } from "../../test/textSize";
import { LibraryMenuSheet } from "./LibraryMenuSheet";

jest.mock("../../native/notifications", () => ({ systemLimit: async () => null }));

const HOME = aSource("http://cz.local", "homelab");

async function show(more: Partial<Parameters<typeof LibraryMenuSheet>[0]> = {}) {
  const fns = { onClose: jest.fn(), onSettings: jest.fn(), onAddSource: jest.fn(), onSource: jest.fn() };
  const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
  const sources = [
    { id: "home", name: "homelab", signedIn: true },
    { id: "work", name: "Work", signedIn: false },
  ];
  await render(<LibraryMenuSheet visible sources={sources} {...fns} {...more} />, { wrapper: Wrapper });
  return fns;
}

describe("LibraryMenuSheet", () => {
  it("lists the servers, and the ways to what isn't in the library", async () => {
    textAt(1);
    await show({ onPair: jest.fn(), onNotifications: jest.fn(), onArchived: jest.fn() });
    expect(await screen.findByRole("button", { name: "Notifications, Off" })).toBeTruthy();
    expect(screen.getAllByRole("button").map((b) => b.props.accessibilityLabel as string)).toEqual([
      "Close",
      "homelab",
      "Work, Signed out",
      "Add server",
      "Pair a CLI",
      "Notifications, Off",
      "Archived",
      "Settings",
    ]);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("has a way out of its own with large text, which can leave nothing to tap beside the sheet", async () => {
    textAt(2);
    const fns = await show();
    await fireEvent.press(screen.getByRole("button", { name: "Close" }));
    expect(fns.onClose).toHaveBeenCalledTimes(1);
  });

  it("closes, then leads to a server's page, signed in or out", async () => {
    const fns = await show();
    await fireEvent.press(screen.getByTestId("menu-source-work"));
    expect(fns.onClose).toHaveBeenCalledTimes(1);
    expect(fns.onSource).toHaveBeenCalledWith("work");
  });

  it.each([
    ["menu-add", "onAddSource"],
    ["menu-pair", "onPair"],
    ["menu-notifications", "onNotifications"],
    ["menu-archived", "onArchived"],
    ["menu-settings", "onSettings"],
  ])("%s closes the menu and runs", async (id, name) => {
    const run = jest.fn();
    const fns = await show({ [name]: run });
    await fireEvent.press(screen.getByTestId(id));
    expect(fns.onClose).toHaveBeenCalledTimes(1);
    expect(run).toHaveBeenCalledTimes(1);
  });

  it("offers no notifications and no pairing while no server is signed in", async () => {
    await show();
    expect(screen.queryByTestId("menu-notifications")).toBeNull();
    expect(screen.queryByTestId("menu-pair")).toBeNull();
  });
});

it("names matching sources by current address in the menu", async () => {
  const moved = { ...HOME, url: "http://cz.local:9090", signedIn: true };
  const fns = await show({ sources: [moved, { ...aSource("http://cz.local:8080", HOME.name), signedIn: false }] });
  await fireEvent.press(screen.getByRole("button", { name: /homelab.*cz.local:9090/ }));
  expect(fns.onSource).toHaveBeenCalledWith(HOME.id);
});
