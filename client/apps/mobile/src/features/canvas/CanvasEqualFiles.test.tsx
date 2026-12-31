// Two files of a canvas with the same contents under two names, in the editor for servers from before notes.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, renderInApp } from "../../test/artifact";
import { tap } from "../../test/tap";
import { CanvasScreen } from "./CanvasScreen";
import { forgetUnsavedCanvases } from "./unsavedCanvases";
import { SAVE_AFTER_MS } from "./useCanvasDraft";

const same = (name: string) => ({ name, type: "image/png", size: 10, sha256: "same" });
const both = ["p1.png", "p1-2.png"];

beforeEach(() => void jest.useFakeTimers());
afterEach(() => {
  forgetUnsavedCanvases("src1");
  jest.useRealTimers();
});

it.each([
  { press: ["p1.png"], left: ["p1-2.png"] },
  { press: ["p1-2.png"], left: ["p1.png"] },
  { press: both, left: [] },
])("removes $press of two equal files and keeps $left", async ({ press, left }) => {
  const saved: unknown[] = [];
  const client = fakeClient({
    draft: () => ({ id: "d1", title: "Plan", body: "words", files: both.map(same), revision: 1 }),
    "draft-save": (o) => {
      saved.push((o as { body: unknown }).body);
      return { id: "d1", updated_at: 1, revision: 2 };
    },
  });
  await renderInApp(<CanvasScreen draftId="d1" />, { client });
  await screen.findByDisplayValue("words");
  for (const name of press) await tap(screen.getByLabelText(`Remove ${name}`));
  await act(async () => jest.advanceTimersByTimeAsync(SAVE_AFTER_MS));
  await waitFor(() => expect(saved.at(-1)).toMatchObject({ body: "words", files: left.map(same) }));
  expect(both.filter((name) => screen.queryByLabelText(`Remove ${name}`))).toEqual(left);
});
