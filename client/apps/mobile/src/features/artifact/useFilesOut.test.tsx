import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { Text } from "react-native";
import { render } from "@testing-library/react-native";
import type { AttachmentView } from "@cadenza/app-transport/api";
import { downloadToShare, pickFolder, saveInto, shareFile } from "../../native/shareFile";
import { useFilesOut } from "./useFilesOut";

jest.mock("../../native/shareFile", () => ({
  downloadToShare: jest.fn(async (_url: string, name: string) => `file:///cache/${name}`),
  pickFolder: jest.fn(async () => ({ uri: "content://pictures" })),
  saveInto: jest.fn(async () => undefined),
  shareFile: jest.fn(async () => undefined),
}));

const SHA = "a".repeat(64);
const PICTURES: AttachmentView[] = [{ index: 0, file: { sha256: SHA, size: 10, type: "image/png", name: "shot.png" } }];
const LINK = "https://files.test/a";
const KEPT = { uri: "file:///kept/shot.png", name: "shot.png", type: "image/png" };

type Args = Parameters<typeof useFilesOut>;
let out: ReturnType<typeof useFilesOut>;
function Probe(props: { resolve: Args[1]; copy?: Args[2] }) {
  out = useFilesOut(PICTURES, props.resolve, props.copy);
  return <Text>ready</Text>;
}

describe("useFilesOut", () => {
  beforeEach(() => void jest.clearAllMocks());

  it("saves the file in the folder the reader picks, under its name", async () => {
    await render(<Probe resolve={async () => LINK} />);
    expect(await out.saveFile(SHA)).toBe("saved");
    expect(downloadToShare).toHaveBeenCalledWith(LINK, "shot.png");
    expect(saveInto).toHaveBeenCalledWith(
      expect.objectContaining({ uri: "content://pictures" }),
      "file:///cache/shot.png",
      "shot.png",
      "image/png",
    );
  });

  it("loads nothing when no folder is picked", async () => {
    jest.mocked(pickFolder).mockResolvedValueOnce(undefined);
    await render(<Probe resolve={async () => LINK} />);
    expect(await out.saveFile(SHA)).toBe("left");
    expect(downloadToShare).not.toHaveBeenCalled();
    expect(saveInto).not.toHaveBeenCalled();
  });

  it("hands on the copy the phone kept, with no connection", async () => {
    const resolve = jest.fn<Args[1]>(() => Promise.reject(new Error("offline")));
    await render(<Probe resolve={resolve} copy={async () => KEPT} />);
    expect(await out.sendFile(SHA)).toBe("sent");
    expect(shareFile).toHaveBeenCalledWith(KEPT.uri, "shot.png", "image/png");
    expect(resolve).not.toHaveBeenCalled();
  });

  it("fails without a connection or a kept copy, and never saves a smaller stand-in", async () => {
    const { rerender } = await render(<Probe resolve={() => Promise.reject(new Error("offline"))} copy={async () => undefined} />);
    await expect(out.sendFile(SHA)).rejects.toThrow("offline");
    await rerender(<Probe resolve={async () => "data:image/webp;base64,AAAA"} />);
    await expect(out.saveFile(SHA)).rejects.toThrow("smaller copy");
    expect(shareFile).not.toHaveBeenCalled();
    expect(saveInto).not.toHaveBeenCalled();
  });
});
