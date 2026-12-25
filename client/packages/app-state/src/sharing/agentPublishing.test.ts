import type { Client } from "@cadenza/app-transport";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { describe, expect, it, vi } from "vitest";
import {
  agentLinkLine,
  agentLinks,
  agentPublishing,
  agentsPublished,
  agentSwitchLabel,
  onAgentsPublish,
  removeAgentLinkAsk,
} from "./agentPublishing.ts";

function server(answers: Record<string, () => unknown>) {
  const call = vi.fn(async (name: string) => answers[name]!());
  return { call } as unknown as Pick<Client, "call"> & { call: typeof call };
}
const features = () => ({ features: ["agent-publishing"] });
const link = (x: Partial<SentCopy> = {}) =>
  ({ sent_by: "codex", machine_id: "m1", host: "Mutex", version: 2, sync: "manual", ...x }) as SentCopy;

describe("agents publishing by themselves", () => {
  it("is what the server says, remembered for the next screen", async () => {
    const now = { on: true, notice: true, hosts: [] };
    const c = server({ version: features, "agent-publishing": () => now });
    expect(agentsPublished(c)).toBe(false);
    expect(await agentPublishing(c)).toEqual(now);
    expect(agentsPublished(c)).toBe(true);
  });

  it("tells who listens about each answer, until they stop", async () => {
    let on = true;
    const c = server({ version: features, "agent-publishing": () => ({ on, notice: false, hosts: [] }) });
    const heard: boolean[] = [];
    const stop = onAgentsPublish(c, (x) => heard.push(x));
    await agentPublishing(c);
    on = false;
    await agentPublishing(c);
    stop();
    await agentPublishing(c);
    expect(heard).toEqual([true, false]);
  });

  it("asks an older server nothing it doesn't know", async () => {
    const c = server({ version: () => ({ features: [] }) });
    expect(await agentPublishing(c)).toBeUndefined();
    expect(await agentLinks(c)).toEqual([]);
    expect(c.call.mock.calls.every(([name]) => name === "version")).toBe(true);
  });

  it("claims nothing when the server doesn't answer", async () => {
    const c = server({
      version: features,
      "agent-publishing": () => {
        throw new Error("offline");
      },
    });
    expect(await agentPublishing(c)).toBeUndefined();
    expect(agentsPublished(c)).toBe(false);
  });

  it("names who made a link, on which computer, where and which version it shows", () => {
    const machines = [{ id: "m1", name: "laptop" }];
    expect(agentLinkLine(link(), machines)).toBe("Codex on laptop · Mutex · version 2");
    expect(agentLinkLine(link({ sync: "auto" }), [])).toBe("Codex · Mutex · version 2 · keeps up to date");
  });

  it("asks before removing, and says so when the place isn't connected any more", () => {
    const c = link({ title: "Plan", audience: "public", host_id: "h1" });
    const h = { id: "h1" } as ShareHost;
    expect(removeAgentLinkAsk(c, [h])).toContain("The address stops working");
    expect(removeAgentLinkAsk(c, undefined)).toContain("The address stops working");
    expect(removeAgentLinkAsk(c, [{ ...h, disconnected: true }])).toContain("Mutex is not connected any more");
    expect(removeAgentLinkAsk(c, [])).toContain("Mutex is not connected any more");
  });

  it("names the place of a link by its address once the place is gone, and doesn't say the link keeps up", () => {
    const c = link({ title: "Plan", audience: "public", host_id: "h1", host: "", sync: "auto", link: "https://cadenza.acme.com/p/x" });
    expect(removeAgentLinkAsk(c, [])).toMatch(/^cadenza\.acme\.com is not connected any more/);
    expect(agentLinkLine(c, [])).toBe("Codex · cadenza.acme.com · version 2");
  });

  it("names a place without a name by its address", () => {
    expect(agentSwitchLabel({ name: "", url: "https://x.test" })).toBe("Agents may publish to https://x.test");
  });
});
