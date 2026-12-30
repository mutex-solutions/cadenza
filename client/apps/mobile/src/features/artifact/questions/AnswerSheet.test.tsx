import { expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { aQuestion, aView } from "../../../test/artifact";
import { openArtifact } from "../../../test/openArtifact";

const mockShow = jest.fn();
jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));
jest.mock("../../../ui/sheetScroll", () => {
  const real = jest.requireActual<typeof import("../../../ui/sheetScroll")>("../../../ui/sheetScroll");
  return { ...real, useSheetScroller: (name?: string) => ({ ...real.useSheetScroller(name), show: mockShow }) };
});

it("brings the field you write in into sight: with large text the question fills the sheet", async () => {
  const proposal = { choices: undefined, proposal_html: "<p>Sync at night</p>", ask_html: "<p>OK?</p>" };
  await openArtifact(aView({ questions: [aQuestion({ id: "a", post_id: "p1", waiting: false, ...proposal })] }));
  await fireEvent.press(screen.getByRole("radio", { name: "2. Change" }));
  await fireEvent.press(screen.getByTestId("ask-note"));
  for (const [i, field] of ["answer-text", "answer-why"].entries()) {
    await fireEvent(screen.getByTestId(field), "focus");
    expect(mockShow).toHaveBeenCalledTimes(i + 1);
    expect(mockShow).toHaveBeenLastCalledWith(expect.anything(), expect.any(Function));
  }
});
