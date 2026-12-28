import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { NoSources } from "./NoSources";
import { screenReaderProblems } from "../../test/a11y";

describe("NoSources", () => {
  it("says there is no server yet, and Connect a server opens Connect your server", async () => {
    const { shell, Wrapper } = shellOf([]);
    await render(<NoSources />, { wrapper: Wrapper });
    expect(screen.getByText(/any time from Settings → Add server/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Connect a server" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source" } });
    expect(screenReaderProblems()).toEqual([]);
  });
});
