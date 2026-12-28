import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { PlainError, type Client } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { anAccessRequest, fakeShell, renderInApp } from "../../test/artifact";
import { shellOf } from "../../test/shellSources";
import { textAt } from "../../test/textSize";
import { showPage } from "../../test/settingsPage";
import { fakeClient } from "../../test/source";
import { tap, withClock } from "../../test/tap";
import { AccessCard } from "../artifact/AccessCard";
import { AgentPublishNotices } from "../library/AgentPublishNotice";
import { SharingPage } from "../settings/SharingPage";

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
const LINE = /can also publish/;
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
    expect(await screen.findByText("Agents can now publish")).toBeTruthy();
    await fireEvent.press(screen.getByRole("switch", { name: "Agents can publish to Mutex" }));
    expect(call).toHaveBeenCalledWith("share-host-set", { params: { id: "h1" }, body: { agents_may_publish: false } });
    await waitFor(() => expect(screen.getByRole("switch").props.accessibilityState.checked).toBe(false));
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByTestId("agent-publish-ok"));
    await waitFor(() => expect(screen.queryByTestId("agent-publish-notice")).toBeNull());
    expect(call).toHaveBeenCalledWith("agent-publishing-seen");
  });

  it("stays when OK didn't reach the server", async () => {
    const { client } = fakeClient(newer({ "agent-publishing-seen": new PlainError("Offline") }));
    await notices(client);
    await fireEvent.press(await screen.findByTestId("agent-publish-ok"));
    expect(await screen.findByText(/Offline/)).toBeTruthy();
    expect(screen.getByTestId("agent-publish-notice")).toBeTruthy();
  });

  it("names the source when there are several", async () => {
    await notices(fakeClient(newer({ "agent-publishing-seen": undefined })).client, [home, work]);
    expect(await screen.findByText("Agents can now publish · Home")).toBeTruthy();
    // One at a time: the other comes after OK.
    expect(screen.queryByText("Agents can now publish · Work")).toBeNull();
    await fireEvent.press(screen.getByTestId("agent-publish-ok"));
    expect(await screen.findByText("Agents can now publish · Work")).toBeTruthy();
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

  it("says reading includes publishing", async () => {
    await renderInApp(card, { client: fakeClient(newer()).client, shell: fakeShell() });
    expect(await screen.findByText("It can also publish pages anyone can open.")).toBeTruthy();
  });

  it("isn't there when agents may publish nowhere", async () => {
    const { client, call } = fakeClient(newer({ "agent-publishing": { on: false, notice: false, hosts: [] } }));
    await renderInApp(card, { client, shell: fakeShell() });
    await waitFor(() => expect(call).toHaveBeenCalledWith("agent-publishing"));
    expect(screen.queryByText(LINE)).toBeNull();
  });
});

describe("Settings → Sharing", () => {
  const show = (answers: Record<string, unknown>) => showPage(<SharingPage />, { "share-hosts": { hosts: [HOST] }, ...answers });

  it("counts the pages agents published, lists them and unpublishes one after asking", async () => {
    textAt(1);
    let copies: unknown[] = [LINK];
    const { call } = await show(
      newer({
        "agent-links": () => ({ copies }),
        machines: { machines: [{ id: "m1", name: "laptop" }] },
        "copy-remove": () => void (copies = []),
      }),
    );
    await fireEvent.press(await screen.findByRole("button", { name: "Agent links, 1" }));
    expect(screen.getByText("Codex · laptop · version 7")).toBeTruthy();
    // The link has a line of its own, cut at its end.
    expect(screen.getByText(/^mutex\.test\//).props.numberOfLines).toBe(1);
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Unpublish Plan" }));
    expect(call).not.toHaveBeenCalledWith("copy-remove", expect.anything());
    await fireEvent.press(screen.getByTestId("agent-link-remove"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("copy-remove", { params: { id: "sc1" } }));
    expect(await screen.findByRole("button", { name: "Agent links, None" })).toBeTruthy();
  });

  it("asks before it unpublishes also after a double tap", () =>
    withClock(async (later) => {
      const { call } = await show(newer({ "agent-links": { copies: [LINK] }, machines: { machines: [] }, "copy-remove": undefined }));
      const row = await screen.findByTestId("agent-links");
      later(1000);
      await tap(row);
      later(1000);
      await tap(screen.getByRole("button", { name: "Unpublish Plan" }));
      later(200);
      await tap(screen.getByTestId("agent-link-remove"));
      expect(call).not.toHaveBeenCalledWith("copy-remove", expect.anything());
    }));

  it("drops a link removed under its place from the count too", async () => {
    let copies: unknown[] = [LINK];
    await show(
      newer({
        "share-hosts": () => ({ hosts: [{ ...HOST, copies }] }),
        "agent-links": () => ({ copies }),
        machines: { machines: [] },
        "copy-remove": () => void (copies = []),
      }),
    );
    await screen.findByRole("button", { name: "Agent links, 1" });
    await fireEvent.press(screen.getByTestId("host-h1"));
    await fireEvent.press(screen.getByRole("button", { name: "Unpublish: Plan" }));
    await fireEvent.press(screen.getByTestId("host-copy-remove"));
    expect(await screen.findByRole("button", { name: "Agent links, None" })).toBeTruthy();
  });

  it("has no list on an older server", async () => {
    await show({ version: {} });
    expect(await screen.findByRole("switch", { name: "Agents can publish" })).toBeTruthy();
    expect(screen.queryByTestId("agent-links")).toBeNull();
  });
});
