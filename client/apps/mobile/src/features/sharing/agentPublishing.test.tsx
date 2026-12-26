import type { ReactNode } from "react";
import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import type { Client } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { anAccessRequest, fakeShell, renderInApp } from "../../test/artifact";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { AccessCard } from "../artifact/AccessCard";
import { AgentPublishNotices } from "../library/AgentPublishNotice";
import { AccessSection } from "../settings/AccessSection";
import { PublicCopiesSection } from "../settings/PublicCopiesSection";

const PLACE = { id: "h1", name: "Mutex", url: "https://mutex.test", agents_may_publish: true };
const HOST = { ...PLACE, publishes: true, copies: [], created_at: 0 };
const LINK = {
  id: "sc1",
  title: "Plan",
  audience: "public",
  host: "Mutex",
  link: "https://mutex.test/p/x",
  sent_by: "codex",
  machine_id: "m1",
  version: 7,
  sync: "manual",
};
const LINE = /can also make public links/;
const home = { id: "home", name: "Home", url: "http://cz.local", addedAt: 0 };
const work = { id: "work", name: "Work", url: "http://work.local", addedAt: 0 };

const newer = (more: Record<string, unknown> = {}) => ({
  version: { features: ["agent-publishing"] },
  "agent-publishing": { on: true, notice: true, hosts: [PLACE] },
  ...more,
});

async function notices(client: Client, list = [home]) {
  const { Wrapper } = shellOf(list, { signedIn: list.map((s) => s.id), client });
  await render(
    <Wrapper>
      <AgentPublishNotices />
    </Wrapper>,
  );
}

describe("the notice after the update", () => {
  it("turns publishing off for a place, and OK hides it for good", async () => {
    const { client, call } = fakeClient(newer({ "share-host-set": HOST, "agent-publishing-seen": undefined }));
    await notices(client);
    expect(await screen.findByText("Agents can now make public links")).toBeTruthy();
    await fireEvent.press(screen.getByRole("switch", { name: "Agents may publish to Mutex" }));
    expect(call).toHaveBeenCalledWith("share-host-set", { params: { id: "h1" }, body: { agents_may_publish: false } });
    await waitFor(() => expect(screen.getByRole("switch").props.accessibilityState.checked).toBe(false));
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByTestId("agent-publish-ok"));
    await waitFor(() => expect(screen.queryByTestId("agent-publish-notice")).toBeNull());
    expect(call).toHaveBeenCalledWith("agent-publishing-seen");
  });

  it("stays when OK didn't reach the server", async () => {
    const { client } = fakeClient(newer({ "agent-publishing-seen": new Error("Offline") }));
    await notices(client);
    await fireEvent.press(await screen.findByTestId("agent-publish-ok"));
    expect(await screen.findByText(/Offline/)).toBeTruthy();
    expect(screen.getByTestId("agent-publish-notice")).toBeTruthy();
  });

  it("names the source when there are several", async () => {
    await notices(fakeClient(newer({ "agent-publishing-seen": undefined })).client, [home, work]);
    expect(await screen.findByText("Agents can now make public links · Home")).toBeTruthy();
    // One at a time: the other comes after OK.
    expect(screen.queryByText("Agents can now make public links · Work")).toBeNull();
    await fireEvent.press(screen.getByTestId("agent-publish-ok"));
    expect(await screen.findByText("Agents can now make public links · Work")).toBeTruthy();
  });

  it("isn't shown once seen, nor for an older server", async () => {
    const seen = fakeClient(newer({ "agent-publishing": { on: true, notice: false, hosts: [PLACE] } }));
    await notices(seen.client);
    await waitFor(() => expect(seen.call).toHaveBeenCalledWith("agent-publishing"));
    expect(screen.queryByTestId("agent-publish-notice")).toBeNull();
    const old = fakeClient({ version: {} });
    await notices(old.client);
    await waitFor(() => expect(old.call).toHaveBeenCalledWith("version"));
    expect(old.call).not.toHaveBeenCalledWith("agent-publishing");
  });
});

describe("the line beside Allow", () => {
  const card = <AccessCard req={anAccessRequest()} onDone={jest.fn()} />;

  it("says reading includes making public links", async () => {
    await renderInApp(card, { client: fakeClient(newer()).client, shell: fakeShell() });
    expect(await screen.findByText("It can also make public links.")).toBeTruthy();
  });

  it("isn't there when agents may publish nowhere", async () => {
    const { client, call } = fakeClient(newer({ "agent-publishing": { on: false, notice: false, hosts: [] } }));
    await renderInApp(card, { client, shell: fakeShell() });
    await waitFor(() => expect(call).toHaveBeenCalledWith("agent-publishing"));
    expect(screen.queryByText(LINE)).toBeNull();
  });

  it("is with the access levels too", async () => {
    const { client } = fakeClient(newer({ access: { level: 2 } }));
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <AccessSection title="Access" />
        </InSource>
      </Wrapper>,
    );
    expect(await screen.findByText("Agents that can read something can also make public links to it.")).toBeTruthy();
  });
});

describe("Settings → Sharing", () => {
  async function show(answers: Record<string, unknown>, beside: ReactNode = null) {
    const { client, call } = fakeClient({ "share-hosts": { hosts: [HOST] }, ...answers });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <PublicCopiesSection title="Sharing" source="Home" />
          {beside}
        </InSource>
      </Wrapper>,
    );
    return call;
  }

  it("lists the links agents made and removes one after asking", async () => {
    let copies: unknown[] = [LINK];
    const call = await show(
      newer({
        "agent-links": () => ({ copies }),
        machines: { machines: [{ id: "m1", name: "laptop" }] },
        "copy-remove": () => void (copies = []),
      }),
    );
    expect(await screen.findByText(/Codex on laptop · Mutex · version 7/)).toBeTruthy();
    expect(screen.getByText(/anything they can open online/)).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Remove the link to Plan" }));
    expect(call).not.toHaveBeenCalledWith("copy-remove", expect.anything());
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(await screen.findByText("No agent has made a public link.")).toBeTruthy();
    expect(call).toHaveBeenCalledWith("copy-remove", { params: { id: "sc1" } });
  });

  it("drops a link removed under its place from the list too", async () => {
    let copies: unknown[] = [LINK];
    await show(
      newer({
        "share-hosts": () => ({ hosts: [{ ...HOST, copies }] }),
        "agent-links": () => ({ copies }),
        machines: { machines: [] },
        "copy-remove": () => void (copies = []),
      }),
    );
    await screen.findByRole("button", { name: "Remove the link to Plan" });
    await fireEvent.press(screen.getByRole("button", { name: "Copies on Mutex" }));
    await fireEvent.press(screen.getByRole("button", { name: "Remove the copy of Plan" }));
    await fireEvent.press(screen.getByTestId("host-copy-remove"));
    expect(await screen.findByText("No agent has made a public link.")).toBeTruthy();
  });

  it("takes the line under Access away when the last switch goes off", async () => {
    let on = true;
    await show(
      newer({
        access: { level: 2 },
        "agent-publishing": () => ({ on, notice: false, hosts: [PLACE] }),
        "share-hosts": () => ({ hosts: [{ ...HOST, agents_may_publish: on }] }),
        "agent-links": { copies: [] },
        machines: { machines: [] },
        "share-host-set": () => void (on = false),
      }),
      <AccessSection title="Access" />,
    );
    await screen.findByText(LINE);
    await fireEvent.press(await screen.findByRole("switch", { name: /^Agents may publish to Mutex/ }));
    await waitFor(() => expect(screen.queryByText(LINE)).toBeNull());
  });

  it("keeps the old words and no list on an older server", async () => {
    await show({ version: {} });
    expect(await screen.findByText(/Agents can publish what they made/)).toBeTruthy();
    expect(screen.queryByText("Links agents made")).toBeNull();
  });
});
