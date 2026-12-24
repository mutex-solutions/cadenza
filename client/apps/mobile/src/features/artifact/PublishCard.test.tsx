import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { PublishCard, publishWhere } from "./PublishCard";

const REQ: PublishRequest = {
  id: "pq1",
  artifact_id: "t1",
  session_id: "s1",
  machine_id: "vm0",
  agent: "claude-code",
  dest: "host",
  host_id: "h1",
  host: "share.example",
  status: "open",
  created_at: Date.now() - 5 * 60_000,
};

describe("publishWhere", () => {
  it("names the share host, or the person for a send", () => {
    expect(publishWhere(REQ)).toBe("publish this to share.example");
    expect(publishWhere({ ...REQ, dest: "person", host: undefined, to: "@mai" })).toBe("send this to @mai");
  });
});

describe("PublishCard", () => {
  it("says who wants to publish where, and allows it", async () => {
    const client = fakeClient({ "publish-request-decide": () => ({}) });
    const shell = fakeShell();
    const onDone = jest.fn();
    await renderInApp(<PublishCard req={REQ} onDone={onDone} />, { client, shell });
    expect(screen.getByText("Publish request")).toBeTruthy();
    expect(screen.getByText(/wants to publish this to share.example/)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("publish-allow"));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(client.call).toHaveBeenCalledWith("publish-request-decide", { params: { id: "pq1" }, body: { decision: "allow" } });
    // The copy is out: an allow has no Undo. A request without a reason shows no quote.
    expect(shell.toast).toHaveBeenCalledWith("Public on share.example", undefined);
    expect(screen.queryByText(/own words/)).toBeNull();
  });

  it("shows the agent's reason as plain text, marked unchecked", async () => {
    await renderInApp(<PublishCard req={{ ...REQ, reason: "<b>finance</b> asked" }} onDone={jest.fn()} />, {
      client: fakeClient({}),
      shell: fakeShell(),
    });
    expect(screen.getByText("“<b>finance</b> asked”")).toBeTruthy();
    expect(screen.getByText(/own words, not checked/)).toBeTruthy();
  });

  it("Undo after Don't allow asks again, and says why when it fails", async () => {
    let gone = false;
    const client = fakeClient({
      version: () => ({ features: ["undo-deny"] }),
      "publish-request-decide": () => ({}),
      "publish-request-undo": () => {
        if (gone) throw new Error("its CLI was removed");
      },
    });
    const shell = fakeShell();
    const onDone = jest.fn();
    await renderInApp(<PublishCard req={REQ} onDone={onDone} />, { client, shell });
    await fireEvent.press(screen.getByTestId("publish-deny"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Not allowed", expect.any(Function)));
    const undo = shell.toast.mock.lastCall?.[1];
    undo?.();
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(2));
    expect(client.call).toHaveBeenLastCalledWith("publish-request-undo", { params: { id: "pq1" } });
    gone = true;
    undo?.();
    await waitFor(() => expect(shell.toast).toHaveBeenLastCalledWith("Its CLI was removed."));
    expect(onDone).toHaveBeenCalledTimes(2);
  });

  it("offers no Undo on a server that has none", async () => {
    const client = fakeClient({ version: () => ({ server: "0.3.1" }), "publish-request-decide": () => ({}) });
    const shell = fakeShell();
    await renderInApp(<PublishCard req={REQ} onDone={jest.fn()} />, { client, shell });
    await fireEvent.press(screen.getByTestId("publish-deny"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Not allowed", undefined));
  });

  it("says just now for a request made this minute", async () => {
    const client = fakeClient({});
    await renderInApp(<PublishCard req={{ ...REQ, created_at: Date.now() }} onDone={jest.fn()} />, { client, shell: fakeShell() });
    expect(screen.getByText("just now")).toBeTruthy();
  });

  it("denies, and shows an error when the answer fails", async () => {
    const client = fakeClient({
      "publish-request-decide": () => {
        throw new Error("gone");
      },
    });
    const onDone = jest.fn();
    await renderInApp(<PublishCard req={{ ...REQ, dest: "person", host: undefined, to: "@mai" }} onDone={onDone} />, {
      client,
      shell: fakeShell(),
    });
    expect(screen.getByText("Send request")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("publish-deny"));
    await waitFor(() =>
      expect(client.call).toHaveBeenCalledWith("publish-request-decide", { params: { id: "pq1" }, body: { decision: "deny" } }),
    );
    expect(onDone).not.toHaveBeenCalled();
  });
});
