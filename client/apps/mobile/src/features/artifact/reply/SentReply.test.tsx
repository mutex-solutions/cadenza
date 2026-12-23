import { describe, expect, it } from "@jest/globals";
import { screen } from "@testing-library/react-native";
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
});
