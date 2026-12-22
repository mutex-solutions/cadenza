import { describe, expect, it, jest } from "@jest/globals";
import { useState } from "react";
import { Text } from "react-native";
import { act } from "@testing-library/react-native";
import type { AttachmentView } from "@cadenza/app-transport/api";
import type { AppContextValue } from "../../context";
import { renderInApp } from "../../test/artifact";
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
});
