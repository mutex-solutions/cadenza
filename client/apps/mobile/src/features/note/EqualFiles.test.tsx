// Two files of a note with the same contents under two names: Remove takes the one that was pressed, and only that.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, screen, waitFor } from "@testing-library/react-native";
import { uploadFiles, type UploadItem } from "@cadenza/app-transport";
import { pickFiles, readFiles } from "../../native/files";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { HOME, source } from "../../test/noteSource";
import { show, status, type } from "../../test/noteScreen";
import { tap } from "../../test/tap";
import { notes } from "./notes";

jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<typeof import("@cadenza/app-transport")>("@cadenza/app-transport"),
  uploadFiles: jest.fn(),
}));

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

const same = (name: string) => ({ name, type: "image/png", size: 10, sha256: "same" });
const both = ["p1.png", "p1-2.png"];
const words = "first\n![one](p1.png)\n![two](p1-2.png)";

const cases = [
  { press: ["p1.png"], left: ["p1-2.png"] },
  { press: ["p1-2.png"], left: ["p1.png"] },
  { press: both, left: [] },
];

async function remove(press: string[]) {
  for (const name of press) await tap(screen.getByLabelText(`Remove ${name}`));
}
const shown = () => both.filter((name) => screen.queryByLabelText(`Remove ${name}`));
const opened = () => waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));

beforeEach(() => {
  jest.useFakeTimers();
  notePage.reset();
  noteMocks.reset();
});
afterEach(() => void jest.useRealTimers());

it.each(cases)("removes $press of two equal pictures and opens again with $left", async ({ press, left }) => {
  const s = source();
  jest.mocked(uploadFiles).mockImplementation(async (_, items) => (items as UploadItem[]).map((i) => same(i.name)));
  jest.mocked(pickFiles).mockResolvedValue([]);
  jest.mocked(readFiles).mockResolvedValue([1, 2].map(() => ({ name: "p1.png", type: "image/png", data: { size: 10 } as Blob })));
  const view = await show({ place: HOME.id }, s.place);
  await opened();
  await type("Trip\nfirst");
  await tap(screen.getByTestId("note-attach"));
  await act(async () => jest.advanceTimersByTimeAsync(2000));
  await type(`Trip\n${words}`);
  expect(shown()).toEqual(both);
  await remove(press);
  await act(async () => jest.advanceTimersByTimeAsync(2000));
  await waitFor(() => expect(status()).toBe("Saved"));
  expect(s.server.saves().at(-1)).toMatchObject({ body: words, files: left.map(same) });
  const [record] = await notes.of(HOME.id).list();
  await view.unmount();
  notePage.reset();
  await show({ place: HOME.id, noteKey: record!.key }, s.place);
  await waitFor(() => expect(notePage.text).toBe(`Trip\n${words}`));
  expect(shown()).toEqual(left);
});

it.each(cases)("removes $press while another device changes the note, and keeps $left", async ({ press, left }) => {
  const s = source();
  s.server.note("t1", words);
  const versions = s.server.notes.get("t1")!.versions;
  versions[0]!.files = both.map(same);
  await show({ place: HOME.id, artifactId: "t1" }, s.place);
  await waitFor(() => expect(shown()).toEqual(both));
  // A list that has just come takes no tap for a moment (useOpeningTap).
  await act(async () => jest.advanceTimersByTimeAsync(1000));
  s.server.personPost("t1", `${words}\nfrom the other device`);
  versions[1]!.files = both.map(same);
  await remove(press);
  await act(async () => jest.advanceTimersByTimeAsync(5000));
  await waitFor(() => expect(status()).toBe("Saved"));
  expect(s.server.saves().at(-1)).toMatchObject({ body: `${words}\nfrom the other device`, files: left.map(same) });
  expect(shown()).toEqual(left);
});
