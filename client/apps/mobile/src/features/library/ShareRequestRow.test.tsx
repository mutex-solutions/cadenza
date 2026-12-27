import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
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
    // Said once: the line above says what it is.
    expect(screen.queryByText(/with you$/)).toBeNull();
    const sender = screen.getByText(/^@alex on cz\.test · /);
    expect(sender.props.numberOfLines).toBeUndefined();
    await fireEvent.press(screen.getByRole("button", { name: "Alex Le wants to share an artifact, @alex on cz.test" }));
    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("opens the request when it is held, too", async () => {
    const onOpen = jest.fn();
    await render(<ShareRequestRow item={item} first last onOpen={onOpen} />);
    await fireEvent(screen.getByTestId("share-row-c1"), "longPress");
    expect(onOpen).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["edit", "Can edit"],
    ["view", "Can view"],
  ])("says what an invitation lets you do, not twice that they want to share (%s)", async (role, may) => {
    await render(<ShareRequestRow item={{ ...item, what: "original", role, kind: "canvas" }} first last onOpen={jest.fn()} />);
    expect(screen.getByText(may)).toBeTruthy();
    expect(screen.queryByText("Wants to share with you")).toBeNull();
    // At large text its end was cut off.
    expect(screen.getByText("Alex Le wants to share a note with you")).not.toHaveProp("numberOfLines");
  });
});
