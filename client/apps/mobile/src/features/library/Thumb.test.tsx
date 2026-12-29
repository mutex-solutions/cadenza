import { renderTrace } from "../../test/renderTrace";
import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { libItem } from "../../test/library";
import { Thumb, type ThumbKeeper } from "./Thumb";

const URL = "https://s.example/files/" + "a".repeat(64) + "?sig=1";
const KEPT = "data:image/webp;base64,AAAA";
const item = (thumb_url?: string) =>
  libItem("a1", { title: "Shot", files: { count: 1, ext: "png", type: "image/png", size: 9 }, ...(thumb_url ? { thumb_url } : {}) });
const keeper = (kept?: string) => ({
  get: jest.fn<ThumbKeeper["get"]>(async () => kept),
  loads: jest.fn<ThumbKeeper["loads"]>(async (url) => url),
});
const image = () => screen.getByTestId("row-thumb-image", { includeHiddenElements: true });

describe("Thumb", () => {
  it("fits the whole drawing in its tile", async () => {
    await render(<Thumb item={{ ...item(URL), kind: "drawing" }} />);
    expect(image().props.resizeMode).toBe("contain");
  });
  it("draws a text-only thumbnail once without looking for a file", async () => {
    const thumbs = keeper();
    const trace = renderTrace("Thumb", () => thumbs.get.mock.calls.map(() => "get"));
    await render(trace.wrap(<Thumb item={libItem("text")} thumbs={thumbs} />));
    trace.step("text thumbnail", 1);
  });

  it("requests a sized decode for both remote and kept row images", async () => {
    await render(<Thumb item={item(URL)} thumbs={keeper(KEPT)} />);
    expect(image().props.resizeMethod).toBe("resize");
    await fireEvent(image(), "error");
    expect(image().props.resizeMethod).toBe("resize");
  });

  it("keeps a file's type whole in its small picture; the row says it in large text too", async () => {
    await render(
      <Thumb item={libItem("a1", { title: "Plan", files: { count: 1, ext: "docx", type: "application/x", size: 9 } })} thumbs={keeper()} />,
    );
    expect(screen.getByText("DOCX", { includeHiddenElements: true }).props.maxFontSizeMultiplier).toBe(1);
  });

  it("shows the source's picture when none is kept, and keeps it, once", async () => {
    const thumbs = keeper();
    const { rerender } = await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    await rerender(<Thumb item={item(URL)} thumbs={thumbs} />);
    expect(image().props.source).toEqual({ uri: URL });
    expect(thumbs.loads).toHaveBeenCalledTimes(1);
    expect(thumbs.loads).toHaveBeenCalledWith(URL);
  });

  it.each(["https://files.example/" + "a".repeat(64), KEPT])("draws what the source has, once (%#)", async (at) => {
    const thumbs = keeper();
    thumbs.loads.mockResolvedValue(at);
    await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    expect(image().props.source).toEqual({ uri: at });
    await act(async () => fireEvent(image(), "error"));
    expect(thumbs.loads).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId("row-thumb-image", { includeHiddenElements: true })).toBeNull();
  });

  it("shows the file's type instead of a picture from somewhere else than its source", async () => {
    for (const kept of [undefined, KEPT]) {
      const thumbs = keeper(kept);
      thumbs.loads.mockRejectedValue(new Error("not a link of the source's"));
      const { unmount } = await render(<Thumb item={item(URL)} thumbs={thumbs} />);
      if (kept) await fireEvent(image(), "error");
      expect(screen.queryByTestId("row-thumb-image", { includeHiddenElements: true })).toBeNull();
      expect(screen.getByText("PNG", { includeHiddenElements: true })).toBeTruthy();
      await unmount();
    }
  });

  it("shows the kept copy without asking the source for it", async () => {
    const thumbs = keeper(KEPT);
    await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    expect(thumbs.get).toHaveBeenCalledWith(URL);
    expect(image().props.source).toEqual({ uri: KEPT });
    expect(thumbs.loads).not.toHaveBeenCalled();
  });

  it("shows the file's type when the source has the same broken picture as the phone", async () => {
    const thumbs = keeper(KEPT);
    thumbs.loads.mockResolvedValue(KEPT);
    await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    await act(async () => fireEvent(image(), "error"));
    expect(screen.getByText("PNG", { includeHiddenElements: true })).toBeTruthy();
  });

  it("draws no picture while the phone looks for its copy", async () => {
    let found = (_kept?: string) => undefined as void;
    const thumbs = { ...keeper(), get: jest.fn<ThumbKeeper["get"]>(() => new Promise((resolve) => (found = resolve))) };
    await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    expect(screen.queryByTestId("row-thumb-image", { includeHiddenElements: true })).toBeNull();
    await act(async () => found(KEPT));
    expect(image().props.source).toEqual({ uri: KEPT });
  });

  it("leaves the picture alone when a reload only signs its link anew, and changes it for another picture", async () => {
    const thumbs = keeper(KEPT);
    const { rerender } = await render(<Thumb item={item(URL)} thumbs={thumbs} />);
    const again = URL.replace("sig=1", "sig=2");
    await rerender(<Thumb item={item(again)} thumbs={thumbs} />);
    expect(thumbs.get).toHaveBeenCalledTimes(1);
    expect(image().props.source).toEqual({ uri: KEPT });
    // The newest link is the one to fall back to.
    await act(async () => fireEvent(image(), "error"));
    expect(image().props.source).toEqual({ uri: again });
    const other = again.replace(/a{64}/, "b".repeat(64));
    await rerender(<Thumb item={item(other)} thumbs={thumbs} />);
    expect(thumbs.get).toHaveBeenLastCalledWith(other);
  });

  it("goes to the source when the kept copy can't be drawn or read", async () => {
    await render(<Thumb item={item(URL)} thumbs={keeper(KEPT)} />);
    await act(async () => fireEvent(image(), "error"));
    expect(image().props.source).toEqual({ uri: URL });
    await screen.unmount();
    const broken = { ...keeper(), get: jest.fn<ThumbKeeper["get"]>(async () => Promise.reject(new Error("disk"))) };
    await render(<Thumb item={item(URL)} thumbs={broken} />);
    expect(image().props.source).toEqual({ uri: URL });
  });

  it("shows the source's picture with nowhere to keep it, and keeps nothing for a row with no picture", async () => {
    await render(<Thumb item={item(URL)} />);
    expect(image().props.source).toEqual({ uri: URL });
    const none = keeper();
    await render(<Thumb item={item()} thumbs={none} />);
    expect(none.get).not.toHaveBeenCalled();
    expect(none.loads).not.toHaveBeenCalled();
  });
});
