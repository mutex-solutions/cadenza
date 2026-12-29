import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { OriginLine } from "./OriginLine";

const copy = {
  sender: "Me",
  fingerprint: "f",
  title: "Plan",
  version: 3,
  opened_at: 1,
  source: "https://studio.test",
  artifact_id: "t_o",
};
const list = [
  { id: "home.test", name: "Home", url: "https://home.test", addedAt: 0 },
  { id: "studio.test", name: "Studio", url: "https://studio.test", addedAt: 1 },
];

/** Shows the line with two sources, Home signed in and Studio signed in or not; the original answers. */
async function show(
  origin: Parameters<typeof OriginLine>[0]["origin"],
  answer: () => unknown = () => ({ posts: [] }),
  signedIn = true,
  sources = list,
) {
  const home = fakeClient({});
  const studio = fakeClient({ "thread-view": answer });
  const conns = {
    "home.test": { client: home, signedIn: true, source: sources[0] },
    "studio.test": { client: studio, signedIn, source: sources[1] },
  };
  const shell = fakeShell({ sources: { list: sources, conns } as never, nav: jest.fn() });
  await renderInApp(<OriginLine origin={origin} />, { shell });
  return { home, studio, shell };
}

describe("where an opened artifact came from", () => {
  it("names who sent a file", async () => {
    await show({ sender: "Mai Tran", fingerprint: "f", title: "Plan", version: 1, opened_at: 1 });
    expect(screen.getByText("From a file · Mai Tran · read-only")).toBeTruthy();
  });

  it("says the original's version now, asked only on its own source, and opens it there", async () => {
    const { home, studio, shell } = await show(copy, () => ({
      posts: [1, 2, 3, 4, 5].map((seq) => ({ id: `p${seq}`, seq, title: "", attachments: [], created_at: 1, question_only: seq === 2 })),
    }));
    // Numbered like the original's own tabs: the question is no version.
    expect(await screen.findByText("Copy from Studio · v2, original now v4")).toBeTruthy();
    expect(studio.call).toHaveBeenCalledWith("thread-view", { params: { id: "t_o" } });
    expect(home.call).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Open original" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "studio.test", id: "t_o" });
  });

  it("finds the original on a source whose server moved, by the address it has now and the one before", async () => {
    const moved = [list[0]!, { ...list[1]!, url: "https://notes.test", addedAs: "https://studio.test" }];
    for (const source of ["https://notes.test", "https://studio.test"]) {
      const { studio, shell } = await show({ ...copy, source }, undefined, true, moved);
      await fireEvent.press(await screen.findByRole("button", { name: "Open original" }));
      expect(studio.call).toHaveBeenCalledWith("thread-view", { params: { id: "t_o" } });
      expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "studio.test", id: "t_o" });
      await screen.unmount();
    }
  });

  it("says when the original is gone, with nothing to open", async () => {
    await show(copy, () => {
      throw new ApiError("not_found", "no artifact", 404);
    });
    expect(await screen.findByText("Copy from Studio · v3 · original no longer available")).toBeTruthy();
    expect(screen.queryByTestId("origin-open")).toBeNull();
  });

  it("asks nobody while its source is signed out, and offers to sign in", async () => {
    const { studio, shell } = await show(copy, undefined, false);
    await fireEvent.press(screen.getByRole("button", { name: "Sign in to Studio to open the original" }));
    expect(shell.nav).toHaveBeenCalledWith({
      type: "push",
      screen: { name: "add-source", url: "https://studio.test", trusted: true, toOpen: true },
    });
    expect(studio.call).not.toHaveBeenCalled();
  });

  it("asks nobody about a source that isn't in your list", async () => {
    const { home, studio } = await show({ ...copy, source: "https://gone.test" });
    expect(screen.getByText("Copy from gone.test · v3")).toBeTruthy();
    expect(screen.queryByTestId("origin-open")).toBeNull();
    expect([home.call, studio.call].flatMap((c) => c.mock.calls)).toEqual([]);
  });
});
