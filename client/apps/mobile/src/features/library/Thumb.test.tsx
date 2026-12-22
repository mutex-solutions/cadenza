import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { libItem } from "../../test/library";
import { Thumb, type ThumbKeeper } from "./Thumb";

const URL = "https://s.example/files/" + "a".repeat(64) + "?sig=1";
const item = (thumb_url?: string) =>
  libItem("a1", { title: "Shot", files: { count: 1, ext: "png", type: "image/png", size: 9 }, ...(thumb_url ? { thumb_url } : {}) });
const keeper = (kept?: string) => ({
  keep: jest.fn<ThumbKeeper["keep"]>(async () => undefined),
  get: jest.fn<ThumbKeeper["get"]>(async () => kept),
});
const image = () => screen.getByTestId("row-thumb-image", { includeHiddenElements: true });

describe("Thumb", () => {
  it("keeps the picture it shows, once", async () => {
    const thumbs = keeper();
    const { rerender } = await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    await rerender(<Thumb item={item(URL)} thumbs={thumbs} />);
    expect(thumbs.keep).toHaveBeenCalledTimes(1);
    expect(thumbs.keep).toHaveBeenCalledWith(URL);
    expect(image().props.source).toEqual({ uri: URL });
  });

  it("shows the kept copy when the source's link fails", async () => {
    const thumbs = keeper("data:image/webp;base64,AAAA");
    await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    await act(async () => fireEvent(image(), "error"));
    expect(thumbs.get).toHaveBeenCalledWith(URL);
    expect(image().props.source).toEqual({ uri: "data:image/webp;base64,AAAA" });
  });

  it("stays as it was when nothing is kept, and keeps nothing for a row with no picture", async () => {
    const thumbs = keeper();
    await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    await act(async () => fireEvent(image(), "error"));
    expect(image().props.source).toEqual({ uri: URL });
    const none = keeper();
    await render(<Thumb item={item()} thumbs={none} />);
    expect(none.keep).not.toHaveBeenCalled();
  });
});
