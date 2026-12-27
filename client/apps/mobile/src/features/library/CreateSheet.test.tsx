import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { SafeArea } from "../../test/safeArea";
import { CreateSheet } from "./CreateSheet";
import { screenReaderProblems } from "../../test/a11y";

const KEYS = ["onCanvas", "onCamera", "onLibrary", "onFiles", "onLink"] as const;

function setup() {
  const fns = { onClose: jest.fn(), onCanvas: jest.fn(), onCamera: jest.fn(), onLibrary: jest.fn(), onFiles: jest.fn(), onLink: jest.fn() };
  return { fns, ui: <CreateSheet visible {...fns} /> };
}

describe("CreateSheet", () => {
  it("offers a canvas, the camera, photos, files and a link, and says agents can't read them yet", async () => {
    const { ui } = setup();
    await render(ui, { wrapper: SafeArea });
    expect(screen.getByRole("header", { name: "Add" })).toBeTruthy();
    expect(screen.getAllByRole("button", { name: /canvas|photo|files|link/ })).toHaveLength(5);
    expect(screen.getByText("Agents can't read what you add until you allow it.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("leaves out New canvas when there's nowhere to write one", async () => {
    await render(
      <CreateSheet visible onClose={jest.fn()} onCamera={jest.fn()} onLibrary={jest.fn()} onFiles={jest.fn()} onLink={jest.fn()} />,
      {
        wrapper: SafeArea,
      },
    );
    expect(screen.queryByText("New canvas")).toBeNull();
    expect(screen.getByText("Upload files")).toBeTruthy();
  });
  it.each([
    ["New canvas", "onCanvas"],
    ["Take a photo or video", "onCamera"],
    ["Choose from photos", "onLibrary"],
    ["Upload files", "onFiles"],
    ["Open a link", "onLink"],
  ] as const)("%s closes the sheet and runs %s", async (label, fn) => {
    const { fns, ui } = setup();
    await render(ui, { wrapper: SafeArea });
    await fireEvent.press(screen.getByText(label));
    expect(fns.onClose).toHaveBeenCalledTimes(1);
    expect(fns[fn]).not.toHaveBeenCalled();
    await waitFor(() => expect(fns[fn]).toHaveBeenCalledTimes(1));
    for (const k of KEYS.filter((k) => k !== fn)) expect(fns[k]).not.toHaveBeenCalled();
  });
});

it("offers From a template when the source supports it", async () => {
  const { fns } = setup();
  await render(<CreateSheet visible {...fns} onTemplate={jest.fn()} />, { wrapper: SafeArea });
  expect(screen.queryByText("From a template")).not.toBeNull();
});
