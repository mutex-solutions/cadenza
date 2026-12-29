import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { colorsFor } from "../lib/palette";
import { Field } from "./Field";
import { screenReaderProblems } from "../test/a11y";

describe("Field", () => {
  it("labels its input and passes text changes through", async () => {
    const onChangeText = jest.fn();
    await render(<Field label="Server" value="" onChangeText={onChangeText} />);
    // The field says its name itself: the label is no stop of its own on an iPhone.
    expect(screen.queryByText("Server")).toBeNull();
    expect(screen.getByText("Server", { includeHiddenElements: true })).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Server"), "https://x.test");
    expect(onChangeText).toHaveBeenCalledWith("https://x.test");
    expect(screenReaderProblems()).toEqual([]);
  });
  it("is tied to its label: with an example in it, TalkBack reads the example instead of the name", async () => {
    await render(<Field label="Server" placeholder="cadenza.home" />);
    const id = screen.getByLabelText("Server").props.accessibilityLabelledBy;
    expect(id).toBeTruthy();
    expect(screen.getByText("Server", { includeHiddenElements: true }).props.nativeID).toBe(id);
  });
  it("draws its example strong enough for the fill behind it", async () => {
    await render(<Field label="Server" placeholder="cadenza.home" />);
    expect(screen.getByLabelText("Server").props.placeholderTextColor).toBe(colorsFor("light", null).colors.mutedOnFill);
  });
  it("has an edge you can see", async () => {
    await render(<Field label="Server" />);
    expect(screen.getByLabelText("Server")).toHaveStyle({ borderColor: colorsFor("light", null).colors.edge });
  });
  it("shows what's wrong right under the input, and tells screen readers", async () => {
    await render(<Field label="Server" value="x" error="That doesn't look like a web address." />);
    expect(screen.getByText("That doesn't look like a web address.")).toBeTruthy();
    expect(screen.getByLabelText("Server").props.accessibilityHint).toBe("That doesn't look like a web address.");
  });
});
