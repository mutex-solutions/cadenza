import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { aThread, aView, fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { screenReaderProblems } from "../../test/a11y";
import { PutBack } from "./PutBack";

const post = (id: string, seq: number) => ({ id, seq, title: "Plan", attachments: [], created_at: 0 });
const view = () => aView({ thread: aThread({ kind: "canvas" }), posts: [post("p1", 1), post("p2", 2)] });

async function show(postId: string, put: () => unknown, features: string[] = ["put-back"]) {
  const client = fakeClient({ version: () => ({ features }), "artifact-put-back": put });
  const s = { client, shell: fakeShell() };
  const on = { onDone: jest.fn(), onRefused: jest.fn() };
  await renderInApp(<PutBack view={view()} postId={postId} {...on} />, s);
  return { ...s, ...on };
}

describe("PutBack", () => {
  it("adds the earlier version as a new one and shows it", async () => {
    const s = await show("p1", () => ({ artifact_id: "t1", post_id: "p3", version: 3 }));
    expect(screen.getByText("This is an older version.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(await screen.findByRole("button", { name: "Put this version back" }));
    expect(s.client.call).toHaveBeenCalledWith("artifact-put-back", { params: { id: "t1" }, body: { version: 1, base_version: 2 } });
    expect(s.shell.toast).toHaveBeenCalledWith("Version 1 is back as version 3");
    expect(s.onDone).toHaveBeenCalledWith("p3");
    expect(s.onRefused).not.toHaveBeenCalled();
  });

  it("changes nothing when something newer came meanwhile, and says so", async () => {
    const s = await show("p1", () => {
      throw Object.assign(new ApiError("conflict", "newer", 409), { artifactId: "t1" });
    });
    await fireEvent.press(await screen.findByRole("button", { name: "Put this version back" }));
    expect(await screen.findByText(/Something newer was added meanwhile/)).toBeTruthy();
    expect(s.onDone).not.toHaveBeenCalled();
    expect(s.onRefused).toHaveBeenCalled();
  });

  it("offers nothing on the latest version, nor on a server that can't", async () => {
    await show("p2", () => ({}));
    expect(screen.queryByTestId("older-version")).toBeNull();
    await screen.unmount();
    const s = await show("p1", () => ({}), []);
    expect(s.client.call).toHaveBeenCalledWith("version");
    expect(screen.queryByTestId("put-back")).toBeNull();
  });
});
