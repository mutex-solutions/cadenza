import { expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import { screenReaderProblems } from "../../test/a11y";
import { textAt } from "../../test/textSize";
import { CommandText } from "./CommandText";
import { EightWords } from "./EightWords";
import { KeyClock } from "./KeyClock";
import { KeyHead } from "./KeyHead";
import { TimeChoice } from "./TimeChoice";

const bare = (text: unknown) => String(text).replaceAll("\u200b", "");

it("a long address is drawn smaller and never cut, and is read as a whole", async () => {
  textAt(1);
  const site = `${"account-check-".repeat(4)}example.com`;
  await render(
    <KeyHead
      above="Claude Code wants to sign in at"
      before="github.com.login."
      name={site}
      odd={["This address has unusual letters.", "Check the end of this address."]}
    />,
  );
  const head = screen.getByRole("header");
  expect(head.props.accessibilityLabel).toBe(`github.com.login.${site}`);
  const name = screen.getByText(/example/);
  const size = () => (StyleSheet.flatten(name.props.style) as { fontSize: number }).fontSize;
  expect(size()).toBe(24);
  await fireEvent(head.parent!, "layout", { nativeEvent: { layout: { width: 358 } } });
  expect(size()).toBe(14);
  expect(bare(name.children[0])).toBe(site);
  expect(name.props.numberOfLines).toBeUndefined();
  expect(screen.getByText("This address has unusual letters.")).toBeTruthy();
  expect(screen.getByText("Check the end of this address.")).toBeTruthy();
});

it("the advice for a key that matters is as dark as the time above it", async () => {
  await render(<KeyClock big="And any command" small="until 14:20" note="For a key that matters, choose Once." />);
  const ink = (text: RegExp) => (StyleSheet.flatten(screen.getByText(text).props.style) as { color: string }).color;
  expect(ink(/choose Once/)).toBe(ink(/until/));
});

it("a command is shown whole with its own lines, and marks a line that only goes on below", async () => {
  await render(<CommandText command={"bash -c 'set -eu\n\n  make'"} testID="command" />);
  expect(screen.getByTestId("command").props.accessibilityLabel).toBe("bash -c 'set -eu\n\n  make'");
  expect(screen.getByText("  make'")).toBeTruthy();
  expect(screen.queryByText(/↳/, { includeHiddenElements: true })).toBeNull();
  await fireEvent(screen.getByText("bash -c 'set -eu"), "textLayout", { nativeEvent: { lines: [{}, {}] } });
  expect(screen.getAllByText(/↳/, { includeHiddenElements: true })).toHaveLength(1);
});

it("the eight words are numbered, for the eye and for a screen reader", async () => {
  const words = ["orbit", "velvet", "canyon", "maple", "signal", "harbor", "ticket", "lantern"];
  await render(<EightWords words={words} />);
  words.forEach((word, i) => expect(screen.getByLabelText(`${i + 1}, ${word}`)).toBeTruthy());
});

it("the time that was asked for is marked, and another can be picked", async () => {
  const onPick = jest.fn();
  const options = [
    { value: 0, label: "Once" },
    { value: 900, label: "15 min" },
  ] as const;
  await render(<TimeChoice label="How long" options={options} value={900} asked={900} askedLabel="asked" onPick={onPick} />);
  expect(screen.getByRole("radio", { name: "15 min, asked" }).props.accessibilityState).toMatchObject({ checked: true });
  await fireEvent.press(screen.getByRole("radio", { name: "Once" }));
  expect(onPick).toHaveBeenCalledWith(0);
  expect(screenReaderProblems()).toEqual([]);
});
