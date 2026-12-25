import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { aReply, renderInApp } from "../../../test/artifact";
import { SentReply } from "./SentReply";

const photo = { sha256: "ab", name: "p.webp", type: "image/webp", size: 1 };

describe("SentReply", () => {
  it.each([
    [1, "1 photo"],
    [2, "2 photos"],
  ])("counts %i sent with it as %s", async (n, text) => {
    await renderInApp(<SentReply reply={aReply({ files: Array.from({ length: n }, () => photo) as never })} colors={{} as never} />);
    expect(screen.getByText(text)).toBeTruthy();
  });

  it("opens the page and part a reply is pinned to, on a version with pages", async () => {
    const slots = [{ name: "checks", label: "Plan / How we check", heading: "How we check" }];
    const data = { slots, pages: [{ id: "plan", title: "Plan", slots: ["checks"] }] };
    const post = { id: "p1", seq: 1, title: "", attachments: [{ index: 0, data }], created_at: 1 };
    const reply = aReply({ kind: "comment", spot: { attachment: 0, block: "checks" } });
    const onShow = jest.fn();
    const { unmount } = await renderInApp(<SentReply reply={reply} post={post} onShow={onShow} colors={{} as never} />);
    await fireEvent.press(screen.getByRole("button", { name: "On How we check, page Plan" }));
    expect(onShow).toHaveBeenCalledWith({ page: "plan", part: "checks" });
    await unmount();
    const flat = { ...post, attachments: [{ index: 0, data: { slots } }] };
    await renderInApp(<SentReply reply={reply} post={flat} onShow={onShow} colors={{} as never} />);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("On Plan / How we check")).toBeTruthy();
  });
});
