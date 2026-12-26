import { describe, expect, it, jest } from "@jest/globals";
import { StyleSheet } from "react-native";
import { Text } from "./Text";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Cell } from "./Cell";
import { CellGroup } from "./CellGroup";
import { LinkButton } from "./LinkButton";
import { screenReaderProblems } from "../test/a11y";
import { textAt } from "../test/textSize";

describe("Cell and CellGroup", () => {
  it("reads a pressable cell with its line under it, and calls onPress", async () => {
    const onPress = jest.fn();
    await render(<Cell title="Security log" sub="Sign-ins and changes" chevron onPress={onPress} />);
    await fireEvent.press(screen.getByRole("button", { name: "Security log, Sign-ins and changes" }));
    expect(onPress).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("is plain text without onPress, with whatever is on its right", async () => {
    await render(<Cell title="Version" sub="0.2.7" right={<Text>right</Text>} />);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("right")).toBeTruthy();
  });
  it("gives its words the whole line with large text, what stands beside them goes under", async () => {
    const row = <Cell testID="row" title="Studio" sub="No answer" right={<Text>Not confirmed</Text>} chevron />;
    const style = (el: { props: { style?: unknown } } | null) => StyleSheet.flatten(el?.props.style as never) as Record<string, unknown>;
    textAt(1);
    await render(row);
    expect(style(screen.getByTestId("row")).flexWrap).toBeUndefined();
    await screen.unmount();
    textAt(2);
    await render(row);
    expect(style(screen.getByTestId("row")).flexWrap).toBe("wrap");
    expect(Number(style(screen.getByText("Studio").parent).flexBasis)).toBeGreaterThan(0);
    // The arrow stays with the word it stands beside.
    expect(style(screen.getByText("Not confirmed").parent)).toMatchObject({ flexDirection: "row", marginLeft: "auto" });
  });
  it("reads its text as one stop, apart from the button next to it", async () => {
    await render(
      <CellGroup testID="phones">
        <Cell title="Pixel 9" sub="Last seen today" right={<LinkButton label="Remove" onPress={() => undefined} />} />
        <Cell title="Old phone" sub="Last seen in May" right={<LinkButton label="Remove" onPress={() => undefined} />} />
      </CellGroup>,
    );
    // Without a stop of its own the text of every row goes to the group, read in one go before the first button.
    for (const name of ["Pixel 9", "Old phone"]) expect(screen.getByText(name).parent).toHaveProp("accessible", true);
    expect(screen.getAllByRole("button", { name: "Remove" })).toHaveLength(2);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("offers the buttons inside a pressable cell as screen-reader actions", async () => {
    const signIn = jest.fn();
    await render(
      <Cell
        title="home"
        sub="Signed out"
        right={<Text>Sign in</Text>}
        actions={[{ label: "Sign in", onPress: signIn }]}
        onPress={() => undefined}
      />,
    );
    const cell = screen.getByRole("button", { name: "home, Signed out" });
    expect(cell.props.accessibilityActions).toEqual([{ name: "Sign in", label: "Sign in" }]);
    await fireEvent(cell, "accessibilityAction", { nativeEvent: { actionName: "Sign in" } });
    expect(signIn).toHaveBeenCalledTimes(1);
  });
  it("reads a radio cell's state", async () => {
    await render(<Cell title="Same computer" role="radio" checked onPress={() => undefined} />);
    expect(screen.getByRole("radio", { name: "Same computer" }).props.accessibilityState).toEqual({ checked: true, disabled: false });
  });
  it("draws the add and danger tones", async () => {
    await render(
      <CellGroup>
        <Cell title="Pair a CLI" icon="plus" tone="add" onPress={() => undefined} />
        <Cell title="Delete account" tone="danger" onPress={() => undefined} />
      </CellGroup>,
    );
    expect(screen.getByText("Pair a CLI")).toHaveStyle({ color: "#4C30DB", fontWeight: "600" });
    expect(screen.getByText("Delete account")).toHaveStyle({ color: "#B3261E" });
  });
  it("skips empty children in a group", async () => {
    const hidden = false;
    await render(
      <CellGroup testID="g">
        <Cell title="One" />
        {hidden && <Cell title="Two" />}
        <Cell title="Three" />
      </CellGroup>,
    );
    expect(screen.queryByText("Two")).toBeNull();
    expect(screen.getByText("Three")).toBeTruthy();
  });
});
