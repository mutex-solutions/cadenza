import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { ScrollView } from "react-native";
import { RoundTabs } from "./RoundTabs";
import { screenReaderProblems } from "../../test/a11y";

const TABS = Array.from({ length: 10 }, (_, i) => ({ value: `p${i + 1}`, label: `Round ${i + 1}` }));
const layout = (x: number, width: number) => ({ nativeEvent: { layout: { x, y: 0, width, height: 30 } } });

describe("RoundTabs (QA F14)", () => {
  it("scrolls the row so the chosen round shows", async () => {
    const scrollTo = jest.spyOn(ScrollView.prototype, "scrollTo").mockImplementation(() => undefined);
    await render(<RoundTabs tabs={TABS} value="p10" onChange={() => undefined} />);
    await fireEvent(screen.getByTestId("round-tabs-scroll"), "layout", layout(0, 400));
    await fireEvent(screen.getByTestId("round-tabs-scroll"), "contentSizeChange", 1100, 36);
    await fireEvent(screen.getByRole("tab", { name: "Round 10" }), "layout", layout(960, 100));
    expect(scrollTo).toHaveBeenLastCalledWith({ x: 700, animated: false });
    scrollTo.mockRestore();
    expect(screenReaderProblems()).toEqual([]);
  });
});
