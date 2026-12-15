import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Field } from "./Field";

describe("Field", () => {
  it("labels its input and passes text changes through", async () => {
    const onChangeText = jest.fn();
    await render(<Field label="Server" value="" onChangeText={onChangeText} />);
    expect(screen.getByText("Server")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Server"), "https://x.test");
    expect(onChangeText).toHaveBeenCalledWith("https://x.test");
  });
});
