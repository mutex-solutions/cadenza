import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { OptionCard } from "./OptionCard";
import { screenReaderProblems } from "../test/a11y";

describe("OptionCard", () => {
  it("reads its title, badge and hint as one button, and reports a tap", async () => {
    const onPress = jest.fn();
    await render(<OptionCard icon="server" title="Home server" badge="Local" hint="http://192.168.1.5:7380" onPress={onPress} />);
    await fireEvent.press(screen.getByRole("button", { name: "Home server, Local, http://192.168.1.5:7380" }));
    expect(onPress).toHaveBeenCalled();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("ignores taps while busy", async () => {
    const onPress = jest.fn();
    await render(<OptionCard title="A" hint="b" busy onPress={onPress} testID="c" />);
    await fireEvent.press(screen.getByTestId("c"));
    expect(onPress).not.toHaveBeenCalled();
  });
});
