import { createClient } from "@cadenza/app-transport";
import { fakeFetch } from "@cadenza/app-transport/test/fakes";
import { describe, expect, it, vi } from "vitest";
import { deleteArtifact, showDeleted } from "./remove.ts";

const refused = (message: string) => ({ status: 409, body: { error: { kind: "conflict", message } } });

/** A server with one artifact, t_1, and three sent copies of it: one is removed already. */
function server(answers: { delete?: object; remove?: object } = {}) {
  const f = fakeFetch({
    "GET /api/v1/artifacts/t_1/copies": () => ({
      body: {
        copies: [
          { id: "c_1", state: "ok" },
          { id: "c_2", state: "removed" },
          { id: "c_3", state: "taken_down" },
        ],
      },
    }),
    "DELETE /api/v1/copies/c_1": () => ({ body: {} }),
    "DELETE /api/v1/copies/c_3": () => answers.remove ?? { body: {} },
    "DELETE /api/v1/artifacts/t_1": () => answers.delete ?? { body: { restore_days: 7 } },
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

  it("removes the copies first when asked, and Undo says they stay removed", async () => {
    const s = server();
    const out = await deleteArtifact(s.client, "t_1", "", true);
    expect(s.calls()).toEqual([
      "GET /api/v1/artifacts/t_1/copies",
      "DELETE /api/v1/copies/c_1",
      "DELETE /api/v1/copies/c_3",
      "DELETE /api/v1/artifacts/t_1",
    ]);
    expect(out.message).toBe("Deleted “Untitled” and its copies");
    expect(await out.undo?.()).toBe("“Untitled” is back. Its removed copies stay removed.");
  });

  it("keeps the artifact when a copy can't be removed", async () => {
    const s = server({ remove: refused("the link was not removed") });
    await expect(deleteArtifact(s.client, "t_1", "Plan", true)).rejects.toThrow("the link was not removed");
    expect(s.calls()).not.toContain("DELETE /api/v1/artifacts/t_1");
  });

  it("offers no Undo on a server that can't bring it back", async () => {
    const out = await deleteArtifact(server({ delete: { body: null } }).client, "t_1", "Plan", false);
    expect(out).toEqual({ message: "Deleted “Plan”. Copies elsewhere stay." });
  });
});

describe("the message after a delete", () => {
  it("lets an Undo that failed be tried again", async () => {
    const toast = vi.fn<(text: string, undo?: () => void) => void>();
    const changed = vi.fn();
    const undo = vi.fn(async () => "Back").mockRejectedValueOnce(new Error("offline"));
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
