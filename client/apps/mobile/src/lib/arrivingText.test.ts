import { describe, expect, it, vi } from "vitest";
import { arriving } from "../test/arriving";
import { arrivingText } from "./arrivingText";

describe("an answer's text as it arrives", () => {
  it("is put together from its pieces, also a letter cut in two, and says when each is here", async () => {
    const { res, piece, end } = arriving();
    const heard = vi.fn();
    const text = arrivingText(res, { heard });
    const bytes = new TextEncoder().encode("tên");
    piece(bytes.slice(0, 2));
    piece(bytes.slice(2));
    expect(heard).toHaveBeenCalledTimes(2);
    end();
    expect(await text).toBe("tên");
  });

  it("is given once enough of it is here", async () => {
    const { res, piece } = arriving();
    const text = arrivingText(res, { max: 5 });
    piece("abc");
    piece("def");
    piece("ghi");
    expect(await text).toBe("abcdef");
  });

  it("is given when all of it was here before it was asked for", async () => {
    const { res } = arriving();
    res.startStreaming = (async () => new TextEncoder().encode("all")) as never;
    expect(await arrivingText(res)).toBe("all");
  });

  it("fails when the connection breaks", async () => {
    const { res, piece, breaks } = arriving();
    const text = arrivingText(res);
    piece("abc");
    breaks("connection lost");
    await expect(text).rejects.toThrow("connection lost");
  });

  it("is read whole from any other answer", async () => {
    expect(await arrivingText(new Response("whole"))).toBe("whole");
  });
});
