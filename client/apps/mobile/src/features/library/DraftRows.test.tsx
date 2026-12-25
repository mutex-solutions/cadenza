import { describe, expect, it } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { aSource, shellOf } from "../../test/shellSources";
import { fakeClient } from "../../test/source";
import { canvasSaved } from "../canvas/unsavedCanvases";
import { DraftRows } from "./DraftRows";
import { screenReaderProblems } from "../../test/a11y";

const HOME = aSource("http://cz.local", "Home");

describe("DraftRows", () => {
  it("lists drafts of new canvases, not of published ones, and goes on writing on tap", async () => {
    const { client } = fakeClient({
      drafts: {
        drafts: [
          { id: "d1", title: "", updated_at: 1 },
          { id: "d2", artifact_id: "t1", title: "Plan", updated_at: 2 },
        ],
      },
    });
    const { shell, Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByText("Untitled canvas")).toBeTruthy();
    expect(screen.queryByText("Plan")).toBeNull();
    await fireEvent.press(screen.getByTestId("draft-d1"));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "canvas", source: HOME.id, draft: "d1" } });
    expect(screenReaderProblems()).toEqual([]);
    expect(screen.getByText("Draft · not published")).toBeTruthy();
  });

  it("says which source each draft is in when there are several", async () => {
    const work = aSource("http://work.local", "Work");
    const { client } = fakeClient({ drafts: { drafts: [{ id: "d1", title: "Plan", updated_at: 1 }] } });
    const { Wrapper } = shellOf([HOME, work], { signedIn: [HOME.id, work.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findAllByText("Plan")).toHaveLength(2);
    for (const name of ["Home", "Work"]) {
      expect(screen.getByRole("button", { name: `Plan, draft in ${name}, not published` })).toBeTruthy();
      expect(screen.getByText(`Draft in ${name} · not published`)).toBeTruthy();
    }
  });

  it("tells two sources of the same name apart by their address", async () => {
    const other = aSource("http://other.local", "Home");
    const { client } = fakeClient({ drafts: { drafts: [{ id: "d1", title: "Plan", updated_at: 1 }] } });
    const { Wrapper } = shellOf([HOME, other], { signedIn: [HOME.id, other.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    expect(await screen.findByText("Draft in Home (cz.local) · not published")).toBeTruthy();
    expect(screen.getByText("Draft in Home (other.local) · not published")).toBeTruthy();
  });

  it("loads again when asked to, and keeps the rows of a source that can't be reached then", async () => {
    let answer = async () => ({ drafts: [{ id: "d1", title: "Plan", updated_at: 1 }] });
    const client = { call: () => answer() } as never;
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    const view = await render(<DraftRows now={60_000} again={0} />, { wrapper: Wrapper });
    expect(await screen.findByText("Plan")).toBeTruthy();
    answer = async () => ({ drafts: [{ id: "d2", title: "Made in the browser", updated_at: 2 }] });
    await view.rerender(<DraftRows now={60_000} again={1} />);
    expect(await screen.findByText("Made in the browser")).toBeTruthy();
    expect(screen.queryByText("Plan")).toBeNull();
    answer = async () => {
      throw new Error("offline");
    };
    await view.rerender(<DraftRows now={60_000} again={2} />);
    await act(async () => undefined);
    expect(screen.getByText("Made in the browser")).toBeTruthy();
  });

  it("shows a draft saved in the background", async () => {
    const answers = { drafts: { drafts: [] as { id: string; title: string; updated_at: number }[] } };
    const { client } = fakeClient(answers);
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id], client });
    await render(<DraftRows now={60_000} />, { wrapper: Wrapper });
    await act(async () => undefined);
    answers.drafts.drafts = [{ id: "d1", title: "Plan", updated_at: 1 }];
    await act(async () => canvasSaved());
    expect(await screen.findByText("Plan")).toBeTruthy();
  });
});
