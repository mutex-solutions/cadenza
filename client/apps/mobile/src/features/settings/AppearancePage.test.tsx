import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { screenReaderProblems } from "../../test/a11y";
import { shellOf } from "../../test/shellSources";
import { AppearancePage } from "./AppearancePage";

async function show(style = "terminal") {
  const s = shellOf([], { over: { look: { style, scheme: "cadenza", font: "geist", textSize: "m" } as never } });
  await render(<AppearancePage />, { wrapper: s.Wrapper });
  return s.shell;
}
const press = (id: string) => fireEvent.press(screen.getByTestId(id));

describe("Appearance", () => {
  it("chooses the theme and the size of text in one press each", async () => {
    const shell = await show();
    expect(screen.getByRole("tab", { name: "System" })).toHaveProp("accessibilityState", { selected: true });
    await fireEvent.press(screen.getByRole("tab", { name: "Dark" }));
    expect(shell.setAppearance).toHaveBeenCalledWith("dark");
    expect(screen.getByRole("tab", { name: "Normal" })).toHaveProp("accessibilityState", { selected: true });
    await fireEvent.press(screen.getByRole("tab", { name: "Large" }));
    expect(shell.setLook).toHaveBeenCalledWith({ textSize: "l" });
    expect(screenReaderProblems()).toEqual([]);
  });

  it("picks a style, and says each name once", async () => {
    const shell = await show();
    expect(screen.getByRole("header", { name: "Style" })).toBeTruthy();
    expect(screen.queryAllByLabelText("Style")).toEqual([]);
    expect(screen.getByRole("radio", { name: "Terminal" })).toBeChecked();
    await press("style-slate");
    expect(shell.setLook).toHaveBeenCalledWith({ style: "slate" });
  });

  it("picks the colours and the font of Terminal in sheets", async () => {
    const shell = await show();
    await fireEvent.press(screen.getByRole("button", { name: "Colours, Cadenza" }));
    await press("pick-nord");
    expect(shell.setLook).toHaveBeenCalledWith({ scheme: "nord" });
    await press("sheet-done");
    await fireEvent.press(screen.getByRole("button", { name: /^Font, Geist/ }));
    await press("pick-jetbrains");
    expect(shell.setLook).toHaveBeenCalledWith({ font: "jetbrains" });
    expect(screenReaderProblems()).toEqual([]);
  });

  it("has colours and a font only under Terminal", async () => {
    await show("slate");
    expect(screen.queryByTestId("row-colours")).toBeNull();
    expect(screen.queryByTestId("row-font")).toBeNull();
  });
});
