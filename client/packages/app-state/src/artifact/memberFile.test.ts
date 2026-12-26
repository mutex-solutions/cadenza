import { expect, it, vi } from "vitest";
import { fileLink } from "./memberFile.ts";

it("asks for a file of somebody else's artifact through that artifact, and for your own by itself", async () => {
  const call = vi.fn().mockResolvedValue({ url: "https://f/1", expires: 1 });
  await fileLink({ call }, "abc", "plan.pdf", "t_1");
  expect(call).toHaveBeenLastCalledWith("member-file", { params: { id: "t_1", sha256: "abc" }, query: { name: "plan.pdf" } });
  await fileLink({ call }, "abc");
  expect(call).toHaveBeenLastCalledWith("file-url", { params: { sha256: "abc" }, query: {} });
});
