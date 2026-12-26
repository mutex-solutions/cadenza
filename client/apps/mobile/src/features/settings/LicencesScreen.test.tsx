import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { screenReaderProblems } from "../../test/a11y";
import { shellOf } from "../../test/shellSources";
import { LicencesScreen } from "./LicencesScreen";

const mockRead = jest.fn<() => Promise<string>>();
jest.mock("../../native/licences", () => ({ licencesText: () => mockRead() }));

beforeEach(() => {
  mockRead.mockReset();
});

describe("LicencesScreen", () => {
  it("shows the text, says whose parts it leaves out, and goes back to Settings", async () => {
    mockRead.mockResolvedValue("Third-party software and fonts in Cadenza\n\nnpm react@19.3.1");
    const { shell, Wrapper } = shellOf([]);
    await render(<LicencesScreen />, { wrapper: Wrapper });
    expect(await screen.findByText(/npm react@19\.3\.1/)).toBeTruthy();
    expect(screen.getByRole("header", { name: "Open-source licences" })).toBeTruthy();
    expect(screen.getByText(/The phone app's own parts, .* are not in it yet/)).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Back to Settings" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
  });

  it("says so when the text can't be read", async () => {
    mockRead.mockRejectedValue(new Error("gone"));
    await render(<LicencesScreen />, { wrapper: shellOf([]).Wrapper });
    expect(await screen.findByText(/could not be read from the app/)).toBeTruthy();
    expect(screen.queryByText("Loading…")).toBeNull();
  });
});
