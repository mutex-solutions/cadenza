import { describe, expect, it, jest } from "@jest/globals";
import * as Clipboard from "expo-clipboard";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { libItem } from "../../test/library";
import { SafeArea } from "../../test/safeArea";
import { ICONS } from "../../ui/icons";
import { RowMenuSheet } from "./RowMenuSheet";
import { screenReaderProblems } from "../../test/a11y";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));

function actions() {
  return { star: jest.fn(), copyLink: jest.fn(), access: jest.fn(), toast: jest.fn() };
}

describe("RowMenuSheet", () => {
  it("is closed with no item", async () => {
    await render(<RowMenuSheet item={null} actions={actions()} onClose={() => undefined} />, { wrapper: SafeArea });
    expect(screen.queryByRole("menuitem")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("is titled by the item and stars it", async () => {
    const a = actions();
    const onClose = jest.fn();
    const item = libItem("a1", { title: "Checkout" });
    await render(<RowMenuSheet item={item} actions={a} onClose={onClose} />, { wrapper: SafeArea });
    expect(screen.getByRole("header", { name: "Checkout" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Star, Keep it at the top" }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(a.star).toHaveBeenCalledWith(item, true);
  });
  it("unstars a starred item; Copy link and Who can read pass the item", async () => {
    const a = actions();
    const item = libItem("a1", { starred: true, title: "" });
    await render(<RowMenuSheet item={item} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    expect(screen.getByRole("header", { name: "Untitled" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Unstar, Remove from Starred" }));
    expect(a.star).toHaveBeenCalledWith(item, false);
    await fireEvent.press(screen.getByRole("menuitem", { name: "Copy link, For people who already have access" }));
    expect(a.copyLink).toHaveBeenCalledWith(item);
    await fireEvent.press(screen.getByRole("menuitem", { name: "Agent access" }));
    expect(a.access).toHaveBeenCalledWith(item);
  });
  it("hides Star, Share and Who can read for a shared copy", async () => {
    const a = actions();
    const item = libItem("c_s1", { title: "Onboarding", author: "shared", shared_url: "https://home.example/s/slug-1" });
    await render(<RowMenuSheet item={item} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    expect(screen.queryByRole("menuitem", { name: /^Star/ })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Share…" })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Agent access" })).toBeNull();
    expect(screen.getByRole("menuitem", { name: /Copy id/ })).toBeTruthy();
  });
  it("offers Remove from my library only for a copy someone sent you, where the source can", async () => {
    const a = { ...actions(), removeReceived: jest.fn() };
    const sent = libItem("c_s1", { title: "Onboarding", author: "shared", shared_url: "https://home.example/s/slug-1" });
    const view = await render(<RowMenuSheet item={sent} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("menuitem", { name: "Remove from my library, The sender won't be told" }));
    expect(a.removeReceived).toHaveBeenCalledWith(sent);
    await view.rerender(<RowMenuSheet item={libItem("a1", { title: "Mine" })} actions={a} onClose={() => undefined} />);
    expect(screen.queryByTestId("row-remove-received")).toBeNull();
    await view.rerender(<RowMenuSheet item={sent} actions={actions()} onClose={() => undefined} />);
    expect(screen.queryByTestId("row-remove-received")).toBeNull();
  });
  it("offers Report only for a copy someone sent you", async () => {
    const a = { ...actions(), report: jest.fn() };
    const sent = libItem("c_s1", { title: "Onboarding", author: "shared", shared_url: "https://home.example/s/slug-1" });
    const view = await render(<RowMenuSheet item={sent} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByTestId("row-report"));
    expect(a.report).toHaveBeenCalledWith(sent);
    await view.rerender(<RowMenuSheet item={libItem("a1", { title: "Mine" })} actions={a} onClose={() => undefined} />);
    expect(screen.queryByTestId("row-report")).toBeNull();
  });
  it("offers Share for work, and not for a row that only holds a question", async () => {
    const a = { ...actions(), share: jest.fn() };
    const work = libItem("a1", { title: "Checkout", template: "report", posts: 1 });
    const view = await render(<RowMenuSheet item={work} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByTestId("row-share"));
    expect(a.share).toHaveBeenCalledWith(work);
    const question = libItem("a2", { title: "Retry or quarantine?", template: "decision", posts: 1 });
    await view.rerender(<RowMenuSheet item={question} actions={a} onClose={() => undefined} />);
    expect(screen.queryByTestId("row-share")).toBeNull();
    expect(screen.getByText("Nothing to share yet")).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Agent access" })).toBeTruthy();
  });
  it("shows the sign of agents only with the words that say which", async () => {
    const drawn = () => JSON.stringify(screen.getByRole("menuitem", { name: /^Agent access/ }));
    const agents = ICONS.agents.flatMap((s) => (s.t === "p" ? [s.d] : []));
    const show = (item: ReturnType<typeof libItem>) => <RowMenuSheet item={item} actions={actions()} onClose={() => undefined} />;
    const view = await render(show(libItem("a1", { access: { mode: "all", grants: 0 } })), { wrapper: SafeArea });
    expect(drawn()).toContain("All my agents");
    for (const d of agents) expect(drawn()).toContain(d);
    // An older server doesn't say who can read it.
    await view.rerender(show(libItem("a1", { access: undefined })));
    for (const d of agents) expect(drawn()).not.toContain(d);
  });
  it("copies the open command and says so", async () => {
    const a = actions();
    await render(<RowMenuSheet item={libItem("a1")} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByRole("menuitem", { name: "Copy id for agents, cadenza open a1" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith("cadenza open a1");
    await waitFor(() => expect(a.toast).toHaveBeenCalledWith("Copied"));
  });
  it("offers Rename for your own upload or canvas, and Delete for any of yours", async () => {
    const a = { ...actions(), rename: jest.fn(), remove: jest.fn() };
    const own = libItem("u1", { title: "Receipts", kind: "upload" });
    const { rerender } = await render(<RowMenuSheet item={own} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    await fireEvent.press(screen.getByTestId("row-rename"));
    expect(a.rename).toHaveBeenCalledWith(own);
    await fireEvent.press(screen.getByTestId("row-delete"));
    expect(a.remove).toHaveBeenCalledWith(own);
    await rerender(<RowMenuSheet item={libItem("a1", { title: "Agent's" })} actions={a} onClose={() => undefined} />);
    expect(screen.queryByTestId("row-rename")).toBeNull();
    expect(screen.getByTestId("row-delete")).toBeTruthy();
  });
  it("unpublishes your own artifact and publishes an unpublished one again; an agent's has neither", async () => {
    const a = { ...actions(), publish: jest.fn() };
    const mine = libItem("u1", { kind: "upload", title: "Plan" });
    const first = await render(<RowMenuSheet item={mine} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    await fireEvent.press(
      screen.getByRole("menuitem", { name: "Unpublish, Hides it from agents and turns off public pages and share links" }),
    );
    expect(a.publish).toHaveBeenCalledWith(mine, false);
    await first.unmount();
    const taken = libItem("u2", { kind: "canvas", title: "Rules", unpublished: true });
    const second = await render(<RowMenuSheet item={taken} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    await fireEvent.press(
      screen.getByRole("menuitem", { name: "Publish again, Agents can read it again. Public pages and share links stay off" }),
    );
    expect(a.publish).toHaveBeenCalledWith(taken, true);
    await second.unmount();
    await render(<RowMenuSheet item={libItem("a1")} actions={a} onClose={() => undefined} />, { wrapper: SafeArea });
    expect(screen.queryByTestId("row-unpublish")).toBeNull();
  });
});
