import { describe, expect, it } from "@jest/globals";
import { renderHook } from "@testing-library/react-native";
import { aThread, aView } from "../../test/artifact";
import { useWriters } from "./writers";

const yuki = { handle: "yuki", name: "Yuki" };
const page = (agent: string) => aView({ thread: { ...aThread(), kind: "page", agent } });

describe("who reads what is written in an artifact", () => {
  it.each([
    ["the one who shared a page they made without an agent", page(""), yuki, true, "Yuki"],
    ["nobody by name on a page of your own", page(""), undefined, true, undefined],
    ["the agent that holds a page", page("codex"), yuki, false, undefined],
  ])("is %s", async (_, view, owner, yours, reader) => {
    const { result } = await renderHook(() => useWriters(view, { owner: owner as never }));
    expect(result.current).toMatchObject({ yours, reader });
  });
});
