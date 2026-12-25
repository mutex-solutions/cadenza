import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { AccessibilityInfo } from "react-native";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { colorsFor } from "../../lib/palette";
import { ShareRequestCard } from "./ShareRequestCard";
import type { ShareActions } from "./useShareRequests";
import { screenReaderProblems } from "../../test/a11y";

const item: SharedItem = {
  id: "c1",
  from: { id: "o_alex", handle: "alex", name: "Alex Le", server: "c.test" },
  state: "request",
  kind: "post",
  created_at: 0,
  updated_at: 0,
};

function actions(over: Partial<ShareActions> = {}): ShareActions {
  return {
    title: jest.fn(async () => "Launch checklist"),
    decide: jest.fn(async () => undefined),
    ...over,
  };
}

describe("ShareRequestCard", () => {
  it("says who sent it and what kind, and shows the title only when asked", async () => {
    const a = actions();
    await render(<ShareRequestCard item={item} actions={a} />);
    expect(screen.getByText("Alex Le wants to share a post")).toBeTruthy();
    expect(screen.getByText("@alex on c.test")).toBeTruthy();
    expect(screen.queryByText(/Launch checklist/)).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Show title" }));
    expect(await screen.findByText("Alex Le wants to share “Launch checklist”")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show title" })).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("draws its quiet lines strong enough for the tint behind them", async () => {
    await render(<ShareRequestCard item={item} actions={actions()} />);
    expect(screen.getByText(S.sharing.requestsHint)).toHaveStyle({ color: colorsFor("light", null).colors.mutedOnFill });
  });

  it("answers with each choice", async () => {
    const a = actions();
    await render(<ShareRequestCard item={item} actions={a} />);
    const action = screen.getByRole("button", { name: "Accept this time" });
    expect(action).toHaveStyle({ flexGrow: 1 });
    expect(action.parent).toHaveStyle({ flexWrap: "wrap" });
    // The filled button is the one that promises nothing for later.
    const { ink } = colorsFor("light", null).colors;
    expect(action).toHaveStyle({ backgroundColor: ink });
    expect(screen.getByRole("button", { name: "Always accept" })).not.toHaveStyle({ backgroundColor: ink });
    const choices: [name: string, decision: string][] = [
      ["Decline", "decline"],
      ["Accept this time", "once"],
      ["Always accept", "always"],
      ["Block and report", "block"],
    ];
    for (const [name, decision] of choices) {
      await fireEvent.press(screen.getByRole("button", { name }));
      await waitFor(() => expect(a.decide).toHaveBeenLastCalledWith(item, decision, undefined));
    }
  });

  it("offers Always accept by the sender's first name", async () => {
    await render(<ShareRequestCard item={item} actions={actions()} />);
    expect(screen.getByText("Always accept from Alex")).toBeTruthy();
  });

  it("tells its sheet it is done after an answer", async () => {
    const onDone = jest.fn();
    await render(<ShareRequestCard item={item} actions={actions()} onDone={onDone} />);
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
  });

  it("says a failed answer on an iPhone, which has no live regions", async () => {
    const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions").mockClear();
    await render(<ShareRequestCard item={item} actions={actions({ decide: () => Promise.reject(new Error("server down")) })} />);
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    await screen.findByText("Server down.");
    expect(say.mock.calls.map((c) => c[0])).toEqual(["Server down."]);
  });
  it("shows a failed answer and flags a look-alike sender", async () => {
    const a = actions({ decide: jest.fn(async () => Promise.reject(new Error("server down"))) });
    await render(<ShareRequestCard item={{ ...item, from: { ...item.from, looks_like: "alex.le" } }} actions={a} sourceName="Work" />);
    expect(screen.getByText(/Looks like @alex.le/)).toBeTruthy();
    expect(screen.getByText(/Work/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    expect((await screen.findByText("Server down.")).props.accessibilityLiveRegion).toBe("polite");
  });
});
