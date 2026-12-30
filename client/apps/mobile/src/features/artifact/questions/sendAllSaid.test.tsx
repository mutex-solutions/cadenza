// What a screen reader says by itself when Send all fails: once, though the bar, the list and the decision show it.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { AccessibilityInfo, Platform } from "react-native";
import { questionWords } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { unsent } from "../../../lib/unsent";
import { aQuestion, aView } from "../../../test/artifact";
import { openArtifact } from "../../../test/openArtifact";

jest.mock("react-native-webview", () => {
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  return { WebView: View };
});
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions");
const press = (id: string) => fireEvent.press(screen.getByTestId(id));
const question = aQuestion({ id: "a", post_id: "p1", waiting: false, text_html: "<p>a?</p>" });
const review = aQuestion({ id: "ok", review: true, choices: undefined, post_id: "p1" });

describe.each(["ios", "android"] as const)("on %s", (os) => {
  beforeEach(() => {
    jest.replaceProperty(Platform, "OS", os);
    say.mockClear();
  });
  afterEach(() => {
    jest.restoreAllMocks();
    unsent.keep("src1", "a", {});
    unsent.keep("src1", "p1.comments", {});
  });

  /** How often it is said: by request, and on Android by each live region that shows it, as its words are new there. */
  const times = (words: string) =>
    say.mock.calls.filter(([text]) => text === words).length +
    (os === "ios" ? 0 : screen.queryAllByText(words).filter((line) => line.props.accessibilityLiveRegion === "polite").length);

  it.each([
    ["a refusal", new ApiError("conflict", "Not now", 409), "Not now."],
    [
      "no connection",
      new ApiError("offline", "Can't reach the server", 0, undefined, undefined, { neverSent: true }),
      questionWords.noConnection,
    ],
    [
      "a lost answer",
      new ApiError("offline", "No reply", 0, undefined, undefined, { reason: "database_away_unsure" }),
      questionWords.maybeSent,
    ],
  ])("%s is said once for each try", async (_, error, words) => {
    await openArtifact(aView({ questions: [question] }), { "send-answers": () => Promise.reject(error) });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("question-queue");
    await press("question-send-all");
    expect(screen.getAllByText(words)).toHaveLength(1);
    expect(times(words)).toBe(1);
    await press("question-send-all");
    expect(times(words)).toBe(2);
    say.mockClear();
    // The list lies over the bar and shows it too.
    await press("question-waiting");
    expect(times(words)).toBe(0);
    await press("list-send-all");
    expect(times(words)).toBe(1);
  });

  it("a refusal is said once beside a decision that shows it too", async () => {
    unsent.keep("src1", "p1.comments", { list: JSON.stringify([{ id: "c1", text: "Shorter" }]) });
    await openArtifact(aView({ questions: [review] }), { "send-answers": () => Promise.reject(new ApiError("conflict", "Not now", 409)) });
    await press("approve");
    expect(screen.getAllByText("Not now.")).toHaveLength(2);
    expect(times("Not now.")).toBe(1);
  });
});
