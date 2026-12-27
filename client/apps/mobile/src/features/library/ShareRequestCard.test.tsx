import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { AccessibilityInfo } from "react-native";
import { ApiError, PlainError } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { colorsFor } from "../../lib/palette";
import { ShareRequestCard } from "./ShareRequestCard";
import type { ShareActions } from "./useShareRequests";
import { screenReaderProblems } from "../../test/a11y";
import { SafeArea } from "../../test/safeArea";
import { fakeClient } from "../../test/source";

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
    await render(<ShareRequestCard item={item} actions={a} />, { wrapper: SafeArea });
    expect(screen.getByText("Alex Le wants to share an artifact")).toBeTruthy();
    expect(screen.getByText(/^@alex on c\.test · /)).toBeTruthy();
    // The sheet's title says that it is a request.
    expect(screen.queryByText(S.sharing.request)).toBeNull();
    expect(screen.queryByText(/Launch checklist/)).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Show title" }));
    expect(await screen.findByText("Alex Le wants to share “Launch checklist”")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show title" })).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("draws its quiet lines strong enough for the tint behind them", async () => {
    await render(<ShareRequestCard item={item} actions={actions()} />);
    expect(screen.getByText("You can view it after you accept. You won't get notifications for requests.")).toHaveStyle({
      color: colorsFor("light", null).colors.mutedOnFill,
    });
  });

  it("answers with each choice", async () => {
    const a = actions();
    await render(<ShareRequestCard item={item} actions={a} />, { wrapper: SafeArea });
    const action = screen.getByRole("button", { name: "Accept once" });
    expect(action).toHaveStyle({ flexGrow: 1 });
    expect(action.parent).toHaveStyle({ flexWrap: "wrap" });
    // The filled button is the one that promises nothing for later.
    const { ink } = colorsFor("light", null).colors;
    expect(action).toHaveStyle({ backgroundColor: ink });
    expect(screen.getByRole("button", { name: "Always accept" })).not.toHaveStyle({ backgroundColor: ink });
    const choices: [name: string, decision: string][] = [
      ["Decline", "decline"],
      ["Accept once", "once"],
      ["Always accept", "always"],
      ["Block and report", "block"],
    ];
    for (const [name, decision] of choices) {
      await fireEvent.press(screen.getByRole("button", { name }));
      if (decision === "block") {
        expect(screen.getByText(/You can undo the block, but not the report/)).toBeTruthy();
        await fireEvent.press(screen.getByTestId("confirm-action"));
      }
      await waitFor(() => expect(a.decide).toHaveBeenLastCalledWith(item, decision, undefined));
    }
  });

  it("offers Always accept without a part of the name, which is the family's in many languages", async () => {
    await render(<ShareRequestCard item={{ ...item, from: { ...item.from, name: "Nguyễn Thị Hoàng Mai Linh" } }} actions={actions()} />);
    expect(screen.getByText("Always accept")).toBeTruthy();
  });

  it("tells its sheet it is done after an answer", async () => {
    const onDone = jest.fn();
    await render(<ShareRequestCard item={item} actions={actions()} onDone={onDone} />);
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
  });

  it("says a failed answer on an iPhone, which has no live regions", async () => {
    const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions").mockClear();
    await render(<ShareRequestCard item={item} actions={actions({ decide: () => Promise.reject(new PlainError("server down")) })} />);
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    await screen.findByText("Server down.");
    expect(say.mock.calls.map((c) => c[0])).toEqual(["Server down."]);
  });
  it("shows a failed answer and flags a look-alike sender", async () => {
    const a = actions({ decide: jest.fn(async () => Promise.reject(new PlainError("server down"))) });
    await render(<ShareRequestCard item={{ ...item, from: { ...item.from, looks_like: "alex.le" } }} actions={a} sourceName="Work" />);
    expect(screen.getByText(/Looks like @alex.le/)).toBeTruthy();
    expect(screen.getByText(/Work/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    expect((await screen.findByText("Server down.")).props.accessibilityLiveRegion).toBe("polite");
  });

  describe("with @names", () => {
    const people = { handle: "", people_field: "known", suggested: "thu.le", suggested_from: "email" };
    const press = (name: string) => fireEvent.press(screen.getByRole("button", { name }));

    it("shows on the first accept how the others will see you, and takes the name with it", async () => {
      const a = actions({ client: fakeClient({ people }).client });
      const onDone = jest.fn();
      await render(<ShareRequestCard item={item} actions={a} onDone={onDone} />);
      expect(await screen.findByText("The others there will see you as @thu.le")).toBeTruthy();
      await press("Accept once");
      await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
      expect(a.decide).toHaveBeenCalledWith(item, "once", undefined, "thu.le");
    });

    it("makes no name live with Decline or Block", async () => {
      const a = actions({ client: fakeClient({ people }).client });
      await render(<ShareRequestCard item={item} actions={a} />, { wrapper: SafeArea });
      await screen.findByTestId("seen-as");
      await press("Decline");
      await press("Block and report");
      await fireEvent.press(screen.getByTestId("confirm-action"));
      await waitFor(() => expect(a.decide).toHaveBeenCalledTimes(2));
      expect(jest.mocked(a.decide).mock.calls.map((c) => c.slice(1))).toEqual([
        ["decline", undefined],
        ["block", undefined],
      ]);
    });

    it("stays open, with nothing accepted, when the name is not free", async () => {
      const error = new ApiError("conflict", "x", 409, undefined, undefined, { reason: "handle_not_free", free: ["thu.47"] });
      const a = actions({ client: fakeClient({ people }).client, decide: jest.fn(() => Promise.reject(error)) });
      const onDone = jest.fn();
      await render(<ShareRequestCard item={item} actions={a} onDone={onDone} />);
      await screen.findByTestId("seen-as");
      await press("Always accept");
      expect(await screen.findByText("@thu.le isn't available.")).toBeTruthy();
      expect(onDone).not.toHaveBeenCalled();
    });

    it("says what a sender was called, that somebody else had the name, and who has none", async () => {
      const day = Date.now() + 86_400_000;
      const from = { ...item.from, was: "alex.le", was_until: day, used_before: "Long Dinh", used_before_until: day };
      const view = await render(<ShareRequestCard item={{ ...item, from }} actions={actions()} />);
      expect(screen.getByText(/^@alex on c\.test · was @alex\.le until /)).toBeTruthy();
      expect(screen.getByText(/^Long Dinh used this name until .* This is someone else\.$/)).toBeTruthy();
      await view.rerender(<ShareRequestCard item={{ ...item, from: { ...item.from, handle: "", name: "" } }} actions={actions()} />);
      expect(screen.getByText("Someone on c.test wants to share an artifact")).toBeTruthy();
      expect(screen.getByText(S.names.noName)).toBeTruthy();
    });
  });
});
