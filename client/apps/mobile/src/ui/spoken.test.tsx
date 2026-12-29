import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { AccessibilityInfo, Platform } from "react-native";
import { UpdateNotice } from "../app/UpdateNotice";
import { EmptyState } from "../features/library/EmptyState";
import { FilterLine } from "../features/library/FilterLine";
import { NewPill } from "../features/library/NewPill";
import { UploadRow, type Row } from "../features/upload/UploadRow";
import { EMPTY_FILTER } from "@cadenza/app-state";
import { Message } from "./Message";
import { Note } from "./Note";
import { ErrorLine, LiveText } from "./spoken";

const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions");
const said = () => say.mock.calls.map((c) => c[0]);
const phone = (os: "ios" | "android") => jest.replaceProperty(Platform, "OS", os);
beforeEach(() => {
  say.mockClear();
  phone("ios");
});
afterEach(() => {
  jest.restoreAllMocks();
});

describe("what a screen reader says by itself", () => {
  it("is said once on an iPhone, and again only when the words change", async () => {
    await render(<LiveText>Server {"down"}.</LiveText>);
    await screen.rerender(<LiveText style={{ color: "red" }}>Server {"down"}.</LiveText>);
    expect(said()).toEqual(["Server down."]);
    await screen.rerender(<LiveText>Back</LiveText>);
    expect(said()).toEqual(["Server down.", "Back"]);
  });
  it("uses the words made for a screen reader", async () => {
    await render(<LiveText accessibilityLabel="Code K Q 7">KQ7</LiveText>);
    expect(said()).toEqual(["Code K Q 7"]);
  });
  it("is left to the live region on Android, so it isn't said twice", async () => {
    phone("android");
    await render(<LiveText>Server down.</LiveText>);
    expect(screen.getByText("Server down.").props.accessibilityLiveRegion).toBe("polite");
    expect(said()).toEqual([]);
  });
  it("isn't said while it is quiet", async () => {
    await render(<LiveText>1 of 3</LiveText>);
    await screen.rerender(<LiveText quiet>2 of 3</LiveText>);
    expect(said()).toEqual(["1 of 3"]);
    await screen.rerender(<LiveText>3 of 3</LiveText>);
    expect(said()).toEqual(["1 of 3", "3 of 3"]);
  });
  it("covers a note's result and a form's error, not an explanation or a countdown", async () => {
    await render(
      <>
        <Note tone="done">Pixel 9 is approved</Note>
        <Note>Kept on this phone.</Note>
        <Message kind="error">Wrong code.</Message>
        <Message quiet>Resend in 29s</Message>
      </>,
    );
    expect(said()).toEqual(["Pixel 9 is approved", "Wrong code."]);
  });
  it.each(["ios", "android"] as const)("covers each file of an upload: its turn, its end and a refusal, on %s", async (os) => {
    phone(os);
    const row = (change: Partial<Row>) => (
      <UploadRow
        busy
        onRemove={jest.fn()}
        row={{ key: 0, file: { uri: "", name: "plan.pdf", type: "application/pdf", size: 9 }, problem: null, state: "waiting", ...change }}
      />
    );
    await render(row({}));
    expect(said()).toEqual([]);
    expect(screen.getByLabelText("plan.pdf, PDF · 9 B")).toBeTruthy();
    await screen.rerender(row({ state: "uploading" }));
    expect(screen.getByLabelText("plan.pdf is uploading, PDF · 9 B")).toBeTruthy();
    await screen.rerender(row({ state: "done" }));
    await screen.rerender(row({ problem: "Too big. Not uploaded.", refusedBy: "home" }));
    expect(said()).toEqual(["plan.pdf is uploading", "plan.pdf uploaded", "plan.pdf. Too big. Not uploaded."]);
  });
  it.each(["ios", "android"] as const)("an error is said once when it comes and once for each change, on %s", async (os) => {
    phone(os);
    const line = (error: string | null, hidden = false) => <ErrorLine testID="line" error={error} hidden={hidden} />;
    await render(line(null));
    expect(said()).toEqual([]);
    await screen.rerender(line("Server down."));
    await screen.rerender(line("Server down."));
    expect(said()).toEqual(["Server down."]);
    // A live region would say it a second time on Android.
    expect(["none", undefined]).toContain(screen.getByTestId("line").props.accessibilityLiveRegion);
    await screen.rerender(line("Server down.", true));
    expect(screen.queryByTestId("line")).toBeNull();
    await screen.rerender(line("Server down."));
    expect(said()).toEqual(["Server down."]);
    await screen.rerender(line("Not now."));
    await screen.rerender(line(null));
    await screen.rerender(line("Not now."));
    expect(said()).toEqual(["Server down.", "Not now.", "Not now."]);
  });
  it("an error that comes while it is hidden is said when it shows", async () => {
    await render(<ErrorLine error="Server down." hidden />);
    expect(said()).toEqual([]);
    await screen.rerender(<ErrorLine error="Server down." />);
    expect(said()).toEqual(["Server down."]);
  });
  it("covers the library's boxes: an update, new artifacts, an empty list, a filter's result", async () => {
    const line = (total?: number) => (
      <FilterLine
        filter={{ ...EMPTY_FILTER, need: true }}
        needsYou={2}
        starred={0}
        shown={2}
        total={total}
        names={{ source: (id) => id, machine: (_s, m) => m }}
        onChange={jest.fn()}
        onOpenFilter={jest.fn()}
      />
    );
    await render(<UpdateNotice sourceName="Work" onDismiss={jest.fn()} />);
    expect(said()).toEqual([expect.stringMatching(/^Update Cadenza\. .*Work/)]);
    say.mockClear();
    await render(<NewPill fresh={2} onPress={jest.fn()} />);
    expect(said()).toEqual(["2 new artifacts"]);
    say.mockClear();
    await render(<NewPill changed={1} onPress={jest.fn()} />);
    expect(said()).toEqual(["1 update"]);
    say.mockClear();
    await render(<EmptyState title="Can't reach Work" body="Check your connection" />);
    expect(said()).toEqual(["Can't reach Work. Check your connection"]);
    say.mockClear();
    await render(line());
    expect(said()).toEqual([]);
    await screen.rerender(line(9));
    expect(said()).toEqual([expect.stringMatching(/2.*9/)]);
  });
});
