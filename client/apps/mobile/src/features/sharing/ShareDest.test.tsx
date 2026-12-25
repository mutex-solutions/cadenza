import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Text } from "react-native";
import { ShareDest } from "./ShareDest";
import { screenReaderProblems } from "../../test/a11y";

describe("ShareDest", () => {
  it("names the place, its address and one line, then what it holds", async () => {
    await render(
      <ShareDest icon="globe" title="Public link on Work" address="cz.work.test" line="Anyone with the link can read it.">
        <Text>inside</Text>
      </ShareDest>,
    );
    expect(screen.getByText("Public link on Work")).toBeTruthy();
    // Whole, also with large text: it says where the copy goes.
    expect(screen.getByText("cz.work.test").props.numberOfLines).toBeUndefined();
    expect(screen.getByText("Anyone with the link can read it.")).toBeTruthy();
    expect(screen.getByText("inside")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByText("Last used")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says when it is the place used last", async () => {
    await render(<ShareDest icon="globe" title="Public link on Work" address="cz.work.test" last />);
    expect(screen.getByText("Last used")).toBeTruthy();
  });

  it("tells a screen reader the address and the line too when it is a button", async () => {
    await render(
      <ShareDest
        icon="plus"
        lead="Free"
        title="Cadenza Hosted"
        address="cadenza.test"
        line="Opens the browser."
        last
        onPress={() => undefined}
      />,
    );
    const button = screen.getByRole("button", { name: "Free: Cadenza Hosted" });
    expect(button.props.accessibilityHint).toBe("cadenza.test, Last used, Opens the browser.");
  });

  it("is a button named by its title when it opens something", async () => {
    const onPress = jest.fn();
    await render(<ShareDest icon="plus" title="Connect another source" onPress={onPress} />);
    await fireEvent.press(screen.getByRole("button", { name: "Connect another source" }));
    expect(onPress).toHaveBeenCalledTimes(1);
  });
});
