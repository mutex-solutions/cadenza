// More files than a canvas can have, in the editor for servers from before notes: the first go in, the others are named.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, screen, waitFor } from "@testing-library/react-native";
import { uploadFiles, type UploadItem } from "@cadenza/app-transport";
import { pickFiles, readFiles } from "../../native/files";
import { fakeClient, renderInApp } from "../../test/artifact";
import { tap } from "../../test/tap";
import { CanvasScreen } from "./CanvasScreen";
import { forgetUnsavedCanvases } from "./unsavedCanvases";
import { SAVE_AFTER_MS } from "./useCanvasDraft";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

const names = (count: number, from = 1) => Array.from({ length: count }, (_, i) => `p${from + i}.png`);
const ref = (name: string) => ({ name, type: "image/png", size: 10, sha256: `sha-${name}` });

beforeEach(() => void jest.useFakeTimers());
afterEach(() => {
  forgetUnsavedCanvases("src1");
  jest.useRealTimers();
});

it.each([
  [0, 20, ""],
  [0, 21, "p21.png wasn't added: you can attach up to 20 files."],
  [15, 10, "p21.png, p22.png, p23.png, p24.png and p25.png weren't added: you can attach up to 20 files."],
])("with %i files there, %i more", async (there, more, says) => {
  const saved: { files: { name: string }[] }[] = [];
  const client = fakeClient({
    draft: () => ({ id: "d1", title: "Plan", body: "words", files: names(there).map(ref), revision: 1 }),
    "draft-save": (o) => {
      saved.push((o as { body: { files: { name: string }[] } }).body);
      return { id: "d1", updated_at: 1, revision: 2 };
    },
  });
  jest.mocked(pickFiles).mockResolvedValue([]);
  jest.mocked(readFiles).mockResolvedValue(names(more, there + 1).map((name) => ({ name, type: "image/png", data: { size: 10 } as Blob })));
  jest.mocked(uploadFiles).mockImplementation(async (_, items) => (items as UploadItem[]).map((i) => ref(i.name)));
  await renderInApp(<CanvasScreen draftId="d1" />, { client });
  await screen.findByDisplayValue("words");
  await tap(screen.getByTestId("canvas-attach"));
  await act(async () => jest.advanceTimersByTimeAsync(SAVE_AFTER_MS));
  await waitFor(() => expect(saved.at(-1)?.files.map((f) => f.name)).toEqual(names(Math.min(20, there + more))));
  // It stays when the others are saved.
  if (says) expect(screen.getByTestId("canvas-left-out")).toHaveTextContent(says);
  else expect(screen.queryByTestId("canvas-left-out")).toBeNull();
});
