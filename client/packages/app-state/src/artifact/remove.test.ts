import { createClient, PlainError } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { describe, expect, it, vi } from "vitest";
import { deleteArtifact, deleteMessage, showDeleted } from "./remove.ts";

const refused = (message: string) => ({ status: 409, body: { error: { kind: "conflict", message } } });

/** A server with one artifact, t_1, and two copies of it that are still out. */
function server(answers: { delete?: object; withCopies?: object } = {}) {
  const f = fakeFetch({
    "DELETE /api/v1/artifacts/t_1": () => answers.delete ?? { body: { restore_days: 7 } },
    "POST /api/v1/artifacts/t_1/delete-with-copies": () => answers.withCopies ?? { body: { restore_days: 7, copies_removed: 2 } },
    "POST /api/v1/artifacts/t_1/restore": () => ({ body: {} }),
  });
  return { client: createClient({ fetch: f.fetch }), calls: () => f.calls.map((c) => `${c.method} ${c.url}`) };
}

describe("deleting an artifact", () => {
  it("leaves its copies alone, and undoes it", async () => {
    const s = server();
    const out = await deleteArtifact(s.client, "t_1", "Plan", false);
    expect(out.message).toBe("Deleted “Plan”. Copies elsewhere stay.");
    expect(await out.undo?.()).toBe("“Plan” is back");
    expect(s.calls()).toEqual(["DELETE /api/v1/artifacts/t_1", "POST /api/v1/artifacts/t_1/restore"]);
  });

  it("asks the server to delete it with its copies in one call, and Undo says they stay removed", async () => {
    const s = server();
    const out = await deleteArtifact(s.client, "t_1", "", true);
    expect(s.calls()).toEqual(["POST /api/v1/artifacts/t_1/delete-with-copies"]);
    expect(out.message).toBe("Deleted “Untitled” and its copies");
    expect(await out.undo?.()).toBe("“Untitled” is back. Its removed copies stay removed.");
  });

  it("says nothing of copies on Undo when there were none", async () => {
    const s = server({ withCopies: { body: { restore_days: 7, copies_removed: 0 } } });
    const out = await deleteArtifact(s.client, "t_1", "Plan", true);
    expect(await out.undo?.()).toBe("“Plan” is back");
  });

  it("never deletes only the artifact when the copies can't go with it", async () => {
    const s = server({ withCopies: refused("the link was not removed") });
    await expect(deleteArtifact(s.client, "t_1", "Plan", true)).rejects.toThrow("the link was not removed");
    expect(s.calls()).toEqual(["POST /api/v1/artifacts/t_1/delete-with-copies"]);
  });

  it("offers no Undo on a server that can't bring it back", async () => {
    const out = await deleteArtifact(server({ delete: { body: null } }).client, "t_1", "Plan", false);
    expect(out).toEqual({ message: "Deleted “Plan”. Copies elsewhere stay." });
  });
});

describe("the Delete message", () => {
  const END = "People lose access and share links stop working. Undo won't bring those back.";

  it("warns of people and share links only when there are any", () => {
    expect(deleteMessage(undefined, 0, 0)).not.toContain(END);
    expect(deleteMessage(true, 1, 0)).toContain(END);
    expect(deleteMessage(true, 0, 1)).toContain(END);
    expect(deleteMessage(false, 0, 2)).toContain(END);
    expect(deleteMessage(false, 0, 0)).not.toContain(END);
  });

  it("says where copies go when the server can't remove them, with or without people", () => {
    expect(deleteMessage(false, 0, 0)).toContain("Settings → Sharing.");
    expect(deleteMessage(true, 1, 0)).toContain("here or later in Settings → Sharing.");
  });
});

describe("the message after a delete", () => {
  it("lets an Undo that failed be tried again", async () => {
    const toast = vi.fn<(text: string, undo?: () => void) => void>();
    const changed = vi.fn();
    const undo = vi.fn(async () => "Back").mockRejectedValueOnce(new PlainError("offline"));
    showDeleted({ message: "Deleted", undo }, toast, changed);
    toast.mock.lastCall?.[1]?.();
    await vi.waitFor(() => expect(toast).toHaveBeenLastCalledWith("Offline.", expect.any(Function)));
    expect(changed).not.toHaveBeenCalled();
    toast.mock.lastCall?.[1]?.();
    await vi.waitFor(() => expect(toast).toHaveBeenLastCalledWith("Back"));
    expect(changed).toHaveBeenCalledTimes(1);
  });

  it("has no Undo when there is none", () => {
    const toast = vi.fn();
    showDeleted({ message: "Deleted" }, toast, vi.fn());
    expect(toast).toHaveBeenCalledWith("Deleted");
  });
});
