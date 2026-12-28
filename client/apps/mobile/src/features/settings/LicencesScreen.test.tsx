import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { colorsFor } from "../../lib/palette";
import { screenReaderProblems } from "../../test/a11y";
import { shellOf } from "../../test/shellSources";
import { LicencesScreen } from "./LicencesScreen";

const mockRead = jest.fn<() => Promise<string>>();
jest.mock("../../native/licences", () => ({ licencesText: () => mockRead() }));

beforeEach(() => {
  mockRead.mockReset();
});

describe("LicencesScreen", () => {
  it("shows the text under the bar of the other pages, and goes back", async () => {
    mockRead.mockResolvedValue("Third-party software and fonts in the Cadenza phone app\n\nnpm react@19.3.1");
    const { shell, Wrapper } = shellOf([]);
    await render(<LicencesScreen />, { wrapper: Wrapper });
    const text = await screen.findByText(/npm react@19\.3\.1/);
    // For reading, not a hint; and an address in it can be copied.
    expect(text).toHaveStyle({ color: colorsFor("light", null).colors.text2 });
    expect(text.props.selectable).toBe(true);
    expect(screen.getByRole("header", { name: "Open-source licences" })).toBeTruthy();
    expect(screen.queryByText(/not in it yet/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
    // Opened from About, it goes back there: its name stands in the bar, once.
    expect(screen.queryByText("Settings")).toBeNull();
    expect(screen.getAllByText("Open-source licences")).toHaveLength(1);
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
  });

  it("joins the lines of a paragraph and leaves out the rules between the texts", async () => {
    const paragraph = "Permission is hereby granted, free of charge, to any person obtaining a copy\nof this software.";
    mockRead.mockResolvedValue(`npm a@1\n\n${"=".repeat(80)}\n${paragraph}\n\n${"=".repeat(80)}\nThis file is generated: go run x\n`);
    await render(<LicencesScreen />, { wrapper: shellOf([]).Wrapper });
    expect(await screen.findByText(/obtaining a copy of this software\.$/)).toBeTruthy();
    expect(screen.queryByText(/=====|This file is generated/)).toBeNull();
  });

  it("says so when the text can't be read", async () => {
    mockRead.mockRejectedValue(new Error("gone"));
    await render(<LicencesScreen />, { wrapper: shellOf([]).Wrapper });
    expect(await screen.findByText(/could not be read from the app/)).toBeTruthy();
    expect(screen.queryByText("Loading…")).toBeNull();
  });
});
