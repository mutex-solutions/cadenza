// The shared pieces of the settings: a row, a switch, a radio, a failure, and the sheets.
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { colorsFor } from "../lib/palette";
import { screenReaderProblems } from "../test/a11y";
import { SafeArea } from "../test/safeArea";
import { textAt } from "../test/textSize";
import { CellGroup } from "./CellGroup";
import { FaultRow } from "./FaultRow";
import { KeepRoom } from "./KeepRoom";
import { NameRow } from "./NameRow";
import { RadioGroup, SettingRadio, SettingSwitch } from "./SettingChoice";
import { breaksAtDots, SettingRow } from "./SettingRow";
import { AskSheet, SettingSheet, ThingSheet } from "./SettingSheet";
import { Text } from "./Text";

const light = colorsFor("light", null).colors;

beforeEach(() => textAt(1));

describe("SettingRow", () => {
  it("is a button read with its value, and a line without a press", async () => {
    const onPress = jest.fn();
    await render(
      <CellGroup>
        <SettingRow icon="sun" title="Appearance" value="Dark" chevron onPress={onPress} />
        <SettingRow title="Made by" value="Mutex Solutions" />
      </CellGroup>,
    );
    await fireEvent.press(screen.getByRole("button", { name: "Appearance, Dark" }));
    expect(onPress).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText("Made by, Mutex Solutions")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Made by/ })).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("breaks an address only at its dots, and reads it whole", async () => {
    await render(<SettingRow title="Address" value={breaksAtDots("homelab.local:8080")} />);
    expect(screen.getByText("homelab.\u200blocal\u200b:8080")).toBeTruthy();
    expect(screen.getByLabelText("Address, homelab.local:8080")).toBeTruthy();
    expect(breaksAtDots("long@acme.example")).toBe("long@\u200bacme.\u200bexample");
  });
  it("stands in the middle of its height, though it may wrap", async () => {
    await render(<SettingRow title="About" value="0.3.16" testID="row" />);
    expect(screen.getByTestId("row")).toHaveStyle({ flexWrap: "wrap", alignContent: "center" });
  });
  it("adds with a quiet plus beside the coloured words", async () => {
    await render(<SettingRow icon="plus" tone="add" title="Add server" onPress={() => undefined} testID="row" />);
    const plus = screen.getByTestId("row").children[0] as unknown as { props: { stroke: string } };
    expect(plus.props.stroke).toBe(light.text2);
    expect(screen.getByText("Add server")).toHaveStyle({ color: light.accentInk });
  });
  it("shows a name as a field to write in", async () => {
    await render(<NameRow name="Work" onSave={() => undefined} testID="name" />);
    expect(screen.getByTestId("name")).toHaveStyle({ borderWidth: 1, borderColor: light.edge, minHeight: 44 });
  });
  it("gives a name in large text a line of its own", async () => {
    textAt(2);
    await render(<NameRow name="Work" onSave={() => undefined} testID="name" />);
    expect(screen.getByTestId("name")).toHaveStyle({ width: 280 });
  });
  it("does nothing at rest", async () => {
    const onPress = jest.fn();
    await render(<SettingRow title="Delete synced copy" tone="danger" disabled onPress={onPress} />);
    await fireEvent.press(screen.getByRole("button", { name: "Delete synced copy", disabled: true }));
    expect(onPress).not.toHaveBeenCalled();
  });
});

describe("a choice", () => {
  it("flips a switch from its words", async () => {
    const onChange = jest.fn();
    await render(<SettingSwitch title="wants access" label="When an agent wants access" value={false} onChange={onChange} />);
    expect(screen.getByRole("switch", { name: "When an agent wants access", checked: false })).toBeTruthy();
    await fireEvent.press(screen.getByText("wants access"));
    expect(onChange).toHaveBeenCalledWith(true);
  });
  it("picks another radio, and nothing on the chosen one", async () => {
    const [a, b] = [jest.fn(), jest.fn()];
    await render(
      <RadioGroup name="Read without asking">
        <SettingRadio title="Own work" checked onPick={a} />
        <SettingRadio title="Everything" sub="Except “Only you” notes" checked={false} onPick={b} />
      </RadioGroup>,
    );
    await fireEvent.press(screen.getByRole("radio", { name: "Own work", checked: true }));
    await fireEvent.press(screen.getByRole("radio", { name: "Everything. Except “Only you” notes", checked: false }));
    expect([a.mock.calls.length, b.mock.calls.length]).toEqual([0, 1]);
    expect(screenReaderProblems()).toEqual([]);
  });
});

describe("FaultRow", () => {
  it("has one button that mends it, named with what is wrong and where", async () => {
    const onPress = jest.fn();
    await render(<FaultRow who="homelab" words="Disconnected" fix={{ label: "Reconnect", onPress }} testID="fault" />);
    await fireEvent.press(screen.getByRole("button", { name: "Reconnect, homelab, Disconnected" }));
    expect(onPress).toHaveBeenCalledTimes(1);
    // The switch above says the server's name already.
    expect(screen.queryByText("homelab")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("keeps its place when mended, without a button", async () => {
    await render(<FaultRow done words="Reconnected" testID="fault" />);
    expect(screen.getByText("Reconnected")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });
});

it("KeepRoom draws what else can stand there, unseen and unheard", async () => {
  await render(
    <KeepRoom ghosts={[<Text key="long">Save notes and uploads to</Text>]}>
      <Text>Save uploads to</Text>
    </KeepRoom>,
  );
  expect(screen.queryByText("Save notes and uploads to")).toBeNull();
  expect(screen.getByText("Save notes and uploads to", { includeHiddenElements: true })).toBeTruthy();
  expect(screen.getByText("Save uploads to")).toBeTruthy();
});

describe("the sheets", () => {
  it("closes with Done, and has no ×", async () => {
    const onClose = jest.fn();
    await render(<SettingSheet visible title="Pictures" onClose={onClose} />, { wrapper: SafeArea });
    expect(screen.queryByTestId("sheet-close")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Done" }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("asks before it does it, with the way back beside it", async () => {
    const [yes, no] = [jest.fn(), jest.fn()];
    await render(
      <AskSheet
        visible
        title="Remove Work from this phone?"
        line="Nothing on Work changes"
        yes="Remove"
        no="Keep it"
        onYes={yes}
        onNo={no}
      />,
      { wrapper: SafeArea },
    );
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    await fireEvent.press(screen.getByRole("button", { name: "Remove" }));
    expect([yes.mock.calls.length, no.mock.calls.length]).toEqual([1, 1]);
  });
  it("asks about one thing in its own sheet, and Keep it leads back", async () => {
    const [onYes, onClose] = [jest.fn(), jest.fn()];
    const sheet = (name?: string) => (
      <ThingSheet name={name} ask="Remove iPad?" verb="Remove" onYes={onYes} onClose={onClose}>
        <SettingRow title="Last seen" value="Yesterday" />
      </ThingSheet>
    );
    const { rerender } = await render(sheet("iPad"), { wrapper: SafeArea });
    expect(screen.getByRole("header", { name: "iPad" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Remove" }));
    expect(screen.getByRole("header", { name: "Remove iPad?" })).toBeTruthy();
    expect(onYes).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    expect(screen.getByRole("header", { name: "iPad" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Remove" }));
    await fireEvent.press(screen.getByRole("button", { name: "Remove" }));
    expect(onYes).toHaveBeenCalledTimes(1);
    // Another thing starts with its facts, not with the question.
    await rerender(sheet());
    await act(async () => rerender(sheet("iPad")));
    expect(screen.getByRole("header", { name: "iPad" })).toBeTruthy();
  });
});
