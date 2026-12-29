import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { renderInApp } from "../../test/artifact";
import { OpenLinkSheet } from "./OpenLinkSheet";

describe("OpenLinkSheet", () => {
  it("names its field Link, not by the example in it", async () => {
    await renderInApp(<OpenLinkSheet visible message="" onOpen={jest.fn()} onClose={jest.fn()} />);
    const id = screen.getByTestId("link-input").props.accessibilityLabelledBy;
    expect(id).toBeTruthy();
    expect(screen.getByText("Link", { includeHiddenElements: true }).props.nativeID).toBe(id);
  });
  it("Open is off until a link is typed, then opens what was typed", async () => {
    const onOpen = jest.fn();
    await renderInApp(<OpenLinkSheet visible message="" onOpen={onOpen} onClose={jest.fn()} />);
    expect(screen.getByRole("header", { name: "Open a link" })).toBeTruthy();
    const open = () => screen.getByRole("button", { name: "Open" });
    expect(open().props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("Link"), "  ");
    expect(open().props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("Link"), "https://cadenza.test/a/t1");
    await fireEvent.press(open());
    expect(onOpen).toHaveBeenCalledWith("https://cadenza.test/a/t1");
  });
  it("the keyboard's go key opens too", async () => {
    const onOpen = jest.fn();
    await renderInApp(<OpenLinkSheet visible message="" onOpen={onOpen} onClose={jest.fn()} />);
    await fireEvent.changeText(screen.getByLabelText("Link"), "https://cadenza.test/a/t1");
    await fireEvent(screen.getByLabelText("Link"), "submitEditing");
    expect(onOpen).toHaveBeenCalledWith("https://cadenza.test/a/t1");
  });
  it("shows the message about the link", async () => {
    await renderInApp(<OpenLinkSheet visible message="That isn't a Cadenza link" onOpen={jest.fn()} onClose={jest.fn()} />);
    expect(screen.getByText("That isn't a Cadenza link")).toBeTruthy();
  });
  it("a tap on the scrim closes it", async () => {
    const onClose = jest.fn();
    await renderInApp(<OpenLinkSheet visible message="" onOpen={jest.fn()} onClose={onClose} />);
    // The scrim sits outside the modal sheet, so screen readers skip it (they use Back).
    await fireEvent.press(screen.getAllByRole("button", { name: "Close", includeHiddenElements: true })[0]!);
    expect(onClose).toHaveBeenCalledTimes(1);
  });
  it("shows nothing while hidden", async () => {
    await renderInApp(<OpenLinkSheet visible={false} message="" onOpen={jest.fn()} onClose={jest.fn()} />);
    expect(screen.queryByLabelText("Link")).toBeNull();
  });
});
