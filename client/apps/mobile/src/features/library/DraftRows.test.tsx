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
