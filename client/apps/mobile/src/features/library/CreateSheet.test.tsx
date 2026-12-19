import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { SafeArea } from "../../test/safeArea";
import { CreateSheet } from "./CreateSheet";

function setup() {
  const fns = { onClose: jest.fn(), onCamera: jest.fn(), onFiles: jest.fn(), onLink: jest.fn() };
  return { fns, ui: <CreateSheet visible {...fns} /> };
}

describe("CreateSheet", () => {
  it("offers photo, files and link, and says agents can't read them yet", async () => {
    const { ui } = setup();
    await render(ui, { wrapper: SafeArea });
    expect(screen.getByRole("header", { name: "Add" })).toBeTruthy();
    expect(screen.getAllByRole("button", { name: /photo|files|link/ })).toHaveLength(3);
    expect(screen.getByText("Agents can't read what you add until you allow it.")).toBeTruthy();
  });
  it.each([
    ["Take a photo or video", "onCamera"],
    ["Upload files", "onFiles"],
    ["Open a link", "onLink"],
  ] as const)("%s closes the sheet and runs %s", async (label, fn) => {
    const { fns, ui } = setup();
    await render(ui, { wrapper: SafeArea });
    await fireEvent.press(screen.getByText(label));
    expect(fns.onClose).toHaveBeenCalledTimes(1);
    expect(fns[fn]).toHaveBeenCalledTimes(1);
    const others = (["onCamera", "onFiles", "onLink"] as const).filter((k) => k !== fn);
    for (const k of others) expect(fns[k]).not.toHaveBeenCalled();
  });
});
