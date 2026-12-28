import { describe, expect, it, jest } from "@jest/globals";
import * as Clipboard from "expo-clipboard";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { Linking } from "react-native";
import { PRIVACY_URL } from "../../lib/privacy";
import { screenReaderProblems } from "../../test/a11y";
import { shellOf } from "../../test/shellSources";
import { AboutPage } from "./AboutPage";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.3.1", nativeBuildVersion: "1000032" }));

async function show() {
  const { shell, Wrapper } = shellOf([]);
  await render(<AboutPage />, { wrapper: Wrapper });
  return shell;
}

describe("About", () => {
  it("copies the version, the commit and the update for a bug report", async () => {
    const shell = await show();
    await fireEvent.press(screen.getByRole("button", { name: "Copy version, 0.3.1 (1000032)" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith(
      expect.stringMatching(/^Cadenza .*0\.3\.1 \(1000032\)\n(Commit \w+\n)?Update none, as installed$/),
    );
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Copied"));
  });

  it("says who made it, and opens the licences, the privacy policy and the welcome", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    const shell = await show();
    expect(screen.getByLabelText("Licence, Apache 2.0")).toBeTruthy();
    expect(screen.getByLabelText("Made by, Mutex Solutions")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Open-source licences" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "licences" } });
    await fireEvent.press(screen.getByRole("button", { name: "Welcome screen" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "welcome" } });
    await fireEvent.press(screen.getByTestId("privacy-policy"));
    expect(open).toHaveBeenCalledWith(PRIVACY_URL);
    open.mockRestore();
    expect(screenReaderProblems()).toEqual([]);
  });
});
