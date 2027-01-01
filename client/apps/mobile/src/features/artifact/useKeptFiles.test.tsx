import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { useState } from "react";
import { Text } from "react-native";
import { act } from "@testing-library/react-native";
import type { AttachmentView } from "@cadenza/app-transport/api";
import type { AppContextValue } from "../../context";
import { fakeSync, renderInApp } from "../../test/artifact";
import { openLocalFile } from "../../native/shareFile";
import { useKeptFiles } from "./useKeptFiles";

jest.mock("../../native/shareFile", () => ({ openLocalFile: jest.fn(async () => undefined) }));

const A = "a".repeat(64);
const B = "b".repeat(64);
const ATTACHMENTS: AttachmentView[] = [{ index: 0, file: { sha256: A, size: 10, type: "image/png", name: "shot.png", preview_sha256: B } }];
const HINTS = { [A]: { type: "image/png", size: 10, name: "shot.png", preview: B }, [B]: { type: "image/webp" } };

type Files = AppContextValue["files"];
const fakeFiles = (notKept: string[] = []) => ({
  keep: jest.fn<Files["keep"]>(async () => undefined),
  get: jest.fn<Files["get"]>(async () => "data:image/png;base64,AAAA"),
  copy: jest.fn<Files["copy"]>(async (sha) =>
    sha === A ? { uri: "file:///kept/open/shot.png", name: "shot.png", type: "image/png" } : undefined,
  ),
  text: jest.fn<Files["text"]>(async () => "kept text"),
  notKept: jest.fn<Files["notKept"]>(async () => notKept),
});

let kept: ReturnType<typeof useKeptFiles> | undefined;
let again = () => undefined as void;
function Probe(props: { attachments?: AttachmentView[] }) {
  const [n, setN] = useState(0);
  again = () => setN(n + 1);
  kept = useKeptFiles(props.attachments);
  return <Text>ready</Text>;
}

describe("useKeptFiles", () => {
  it("keeps the files the version names, once, and asks for one with what is known about it", async () => {
    const files = fakeFiles();
    await renderInApp(<Probe attachments={ATTACHMENTS} />, { files });
    expect(files.keep).toHaveBeenCalledWith(HINTS);
    await act(async () => again());
    expect(files.keep).toHaveBeenCalledTimes(1);
    expect(await kept?.resolveFile(A)).toBe("data:image/png;base64,AAAA");
    expect(files.get).toHaveBeenCalledWith(A, HINTS);
  });

  it("gives the viewer the phone kept, and keeps nothing before a version arrives", async () => {
    const files = fakeFiles();
    await renderInApp(<Probe />, { files, viewerJs: "var CadenzaViewer={};" });
    expect(files.keep).toHaveBeenCalledWith({});
    expect(await kept?.viewer()).toBe("var CadenzaViewer={};");
  });

  it("names the files that weren't saved, once they were kept", async () => {
    const files = fakeFiles(["demo.mp4"]);
    await renderInApp(<Probe attachments={ATTACHMENTS} />, { files });
    expect(files.notKept).toHaveBeenCalledWith(HINTS);
    expect(kept?.notKept).toEqual(["demo.mp4"]);
  });

  it("opens a kept file from the phone under its name and type, and nothing for a file not kept", async () => {
    const files = fakeFiles();
    await renderInApp(<Probe attachments={ATTACHMENTS} />, { files });
    await kept?.openKept(A);
    expect(files.copy).toHaveBeenCalledWith(A, HINTS);
    expect(openLocalFile).toHaveBeenCalledWith("file:///kept/open/shot.png", "shot.png", "image/png");
    await kept?.openKept(B);
    expect(openLocalFile).toHaveBeenCalledTimes(1);
  });

  it("reads a kept file's text for the viewer, with what is known about the version's files", async () => {
    const files = fakeFiles();
    await renderInApp(<Probe attachments={ATTACHMENTS} />, { files });
    expect(await kept?.readKept(A)).toBe("kept text");
    expect(files.text).toHaveBeenCalledWith(A, HINTS);
  });

  /** A source that can go away and come back. */
  function source(connection: string) {
    const sync = fakeSync();
    let state = { ...sync.getState(), connection } as ReturnType<typeof sync.getState>;
    const heard = new Set<() => void>();
    Object.assign(sync, {
      getState: () => state,
      subscribe: (f: () => void) => (heard.add(f), () => heard.delete(f)),
    });
    const is = (now: string) =>
      act(async () => {
        state = { ...state, connection: now } as typeof state;
        heard.forEach((f) => f());
      });
    return { sync, is };
  }

  /** Longer than every wait. */
  const LATER = 16_000;
  const pass = (ms: number) => act(async () => void (await jest.advanceTimersByTimeAsync(ms)));

  describe("once more", () => {
    beforeEach(() => void jest.useFakeTimers());
    afterEach(() => {
      jest.useRealTimers();
      jest.restoreAllMocks();
    });

    it("tries the files that weren't saved a while after the source answers again, and then no longer names them", async () => {
      jest.spyOn(Math, "random").mockReturnValue(0.5);
      const files = fakeFiles(["shot.png"]);
      const { sync, is } = source("offline");
      await renderInApp(<Probe attachments={ATTACHMENTS} />, { files, sync });
      expect(kept?.notKept).toEqual(["shot.png"]);
      expect(kept?.away).toBe(true);
      files.keep.mockClear();
      await is("connecting");
      expect(kept?.away).toBe(true);
      files.notKept.mockResolvedValue([]);
      await is("polling");
      expect(kept?.away).toBe(false);
      await is("live");
      await pass(11_900);
      expect(files.keep).not.toHaveBeenCalled();
      await pass(200);
      expect(files.keep.mock.calls).toEqual([[HINTS, true]]);
      expect(kept?.notKept).toEqual([]);
      await pass(600_000);
      expect(files.keep).toHaveBeenCalledTimes(1);
    });

    it("tries them in one go when files come that hadn't, though nobody knew that the source was away", async () => {
      const files = fakeFiles(["shot.png"]);
      await renderInApp(<Probe attachments={ATTACHMENTS} />, { files });
      files.keep.mockClear();
      files.notKept.mockResolvedValue([]);
      for (let i = 0; i < 8; i++) {
        await act(async () => void (await kept?.resolveFile(i % 2 ? A : B, true)));
        await pass(900);
      }
      expect(files.get).toHaveBeenCalledWith(A, HINTS, true);
      await pass(LATER);
      expect(files.keep.mock.calls).toEqual([[HINTS, true]]);
      expect(kept?.notKept).toEqual([]);
    });

    it("tries nothing more by itself while the file still doesn't come", async () => {
      const files = fakeFiles(["shot.png"]);
      files.get.mockRejectedValue(new Error("offline"));
      await renderInApp(<Probe attachments={ATTACHMENTS} />, { files });
      await act(async () => void (await kept?.resolveFile(A, true).catch(() => undefined)));
      await pass(LATER);
      expect(files.keep).toHaveBeenCalledTimes(1);
      expect(kept?.notKept).toEqual(["shot.png"]);
    });

    it("tries nothing more once the artifact is left", async () => {
      const files = fakeFiles(["shot.png"]);
      const { sync, is } = source("offline");
      const { unmount } = await renderInApp(<Probe attachments={ATTACHMENTS} />, { files, sync });
      files.keep.mockClear();
      await is("live");
      await unmount();
      await pass(LATER);
      expect(files.keep).not.toHaveBeenCalled();
    });
  });
});
