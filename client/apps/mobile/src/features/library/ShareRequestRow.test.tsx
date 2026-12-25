import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import type { SharedItem } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
import { ShareRequestRow } from "./ShareRequestRow";

const item: SharedItem = {
  id: "c1",
  from: { id: "o_alex", handle: "alex", name: "Alex Le", server: "cz.test" },
  state: "request",
  kind: "post",
  created_at: 0,
  updated_at: 0,
};

describe("ShareRequestRow", () => {
  it("opens the request, and wraps what it says instead of cutting it in large text", async () => {
    const onOpen = jest.fn();
    await render(<ShareRequestRow item={item} first last onOpen={onOpen} />);
    const flag = screen.getByText("Wants to share with you");
    expect(StyleSheet.flatten(flag.props.style)).toMatchObject({ flexShrink: 1 });
    expect(StyleSheet.flatten(screen.getByTestId("share-row-meta").props.style)).toMatchObject({ flexWrap: "wrap" });
    await fireEvent.press(screen.getByRole("button", { name: /@alex on cz\.test, wants to share with you$/ }));
    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });
});
