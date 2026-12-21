import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Field } from "./Field";
import { screenReaderProblems } from "../test/a11y";

describe("Field", () => {
  it("labels its input and passes text changes through", async () => {
    const onChangeText = jest.fn();
    await render(<Field label="Server" value="" onChangeText={onChangeText} />);
    expect(screen.getByText("Server")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Server"), "https://x.test");
    expect(onChangeText).toHaveBeenCalledWith("https://x.test");
    expect(screenReaderProblems()).toEqual([]);
  });
  it("shows what's wrong right under the input, and tells screen readers", async () => {
    await render(<Field label="Server" value="x" error="That doesn't look like a web address." />);
    expect(screen.getByText("That doesn't look like a web address.")).toBeTruthy();
    expect(screen.getByLabelText("Server").props.accessibilityHint).toBe("That doesn't look like a web address.");
  });
});
