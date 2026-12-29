// What a screen reader comes to, and what first: read from the parts as they are drawn. An iPhone's own order is tried there.
import { describe, expect, it, jest } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { StyleSheet, type TextStyle } from "react-native";
import { QuestionBar } from "../features/artifact/questions/QuestionBar";
import { OfflineLine } from "../features/library/OfflineLine";
import { UploadRow } from "../features/upload/UploadRow";
import { SafeArea } from "../test/safeArea";
import { Sheet } from "./Sheet";
import { notRead } from "./spoken";

/** How high the box of a line of words is, which starts as much above the words as it ends below; it takes no more room. */
function startsAtLeast(style: unknown): number {
  // A line without a height of its own is as high as the font: 1.3 of its size.
  const {
    fontSize = 0,
    lineHeight = 1.3 * fontSize,
    paddingVertical,
    marginVertical,
  } = StyleSheet.flatten<TextStyle>(style as TextStyle) ?? {};
  expect(Number(paddingVertical ?? 0) + Number(marginVertical ?? 0)).toBe(0);
  return lineHeight + 2 * Number(paddingVertical ?? 0);
}

describe("a screen reader", () => {
  it("VoiceOver comes to the words of the offline line before its taller button, and nothing moves for it", async () => {
    await render(<OfflineLine text="Can't reach Work." above={0} onRoom={jest.fn()} onRetry={jest.fn()} />);
    expect(startsAtLeast(screen.getByTestId("offline-line").props.style)).toBeGreaterThanOrEqual(44);
  });
  it("VoiceOver comes to a sheet's title before its taller Close, and nothing moves for it", async () => {
    await render(<Sheet visible title="Filter" onClose={jest.fn()} children={null} />, { wrapper: SafeArea });
    expect(startsAtLeast(screen.getByRole("header", { name: "Filter" }).props.style)).toBeGreaterThanOrEqual(44);
  });
  it("passes over the tile and the check of an uploaded file, whose line says both", async () => {
    const file = { uri: "", name: "plan.pdf", type: "application/pdf", size: 9 };
    await render(<UploadRow busy onRemove={jest.fn()} row={{ key: 0, file, problem: null, state: "done" }} />);
    expect(screen.queryByText("PDF")).toBeNull();
    expect(screen.getByText("PDF", { includeHiddenElements: true }).parent!.props).toMatchObject(notRead);
    expect(screen.queryByTestId("upload-uploaded")).toBeNull();
    expect(screen.getByTestId("upload-uploaded", { includeHiddenElements: true }).props).toMatchObject(notRead);
  });
  it("passes over the dot between what waits and Send all", async () => {
    await render(<QuestionBar text="1 left" waiting={2} sending={false} held={false} onList={jest.fn()} onSendAll={jest.fn()} />);
    expect(screen.queryByText("·")).toBeNull();
    expect(screen.getByText("·", { includeHiddenElements: true }).props).toMatchObject(notRead);
  });
});
