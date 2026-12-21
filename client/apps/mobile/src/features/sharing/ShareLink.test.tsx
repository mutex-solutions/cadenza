import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import { fakeShell, renderInApp } from "../../test/artifact";
import { ShareLink } from "./ShareLink";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));

describe("ShareLink", () => {
  it("shows the link without its scheme and copies all of it", async () => {
    const shell = fakeShell();
    await renderInApp(<ShareLink link="https://cz.work.test/p/plan" label="Public link on Work" />, { shell });
    expect(screen.getByText("cz.work.test/p/plan")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Copy: Public link on Work" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cz.work.test/p/plan");
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Link copied"));
  });
});
