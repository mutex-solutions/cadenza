import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { useState } from "react";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { StyleSheet, type TextStyle } from "react-native";
import { ApiError, PlainError } from "@cadenza/app-transport";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { colorsFor } from "../../lib/palette";
import { PublishCard, publishWhere } from "./PublishCard";
import { textAt } from "../../test/textSize";
import { settle } from "./useSettled";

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

const HOLD = settle.ms;
beforeEach(() => void (settle.ms = 0));
afterEach(() => void (settle.ms = HOLD));

const allowable = () => waitFor(() => expect(screen.getByTestId("publish-allow")).toBeEnabled());

/** Presses Allow once the card has been in place long enough. */
async function allow(): Promise<void> {
  await allowable();
  await fireEvent.press(screen.getByTestId("publish-allow"));
}

describe("publishWhere", () => {
  it("names the share host, or the person for a send", () => {
    expect(publishWhere(REQ)).toBe("publish this to share.example");
    expect(publishWhere({ ...REQ, dest: "person", host: undefined, to: "@mai" })).toBe("send this to @mai");
  });
});

describe("PublishCard", () => {
  it.each([
    [1, false],
    [1.94, false],
    [3.12, true],
  ])("with text at %s the time under the heading, which has the whole line: %s", async (size, under) => {
    textAt(size);
    await renderInApp(<PublishCard req={{ ...REQ, created_at: Date.now() }} onDone={jest.fn()} />, {
      client: fakeClient({}),
      shell: fakeShell(),
    });
    const styleOf = (el: { props: { style?: unknown } } | null) => StyleSheet.flatten(el!.props.style as TextStyle) ?? {};
    expect(styleOf(screen.getByText("Publish request").parent).flexWrap).toBe(under ? "wrap" : undefined);
    expect(styleOf(screen.getByText("just now")).flexBasis).toBe(under ? "100%" : undefined);
    textAt(2);
  });
  it("says who wants to publish where, and allows it", async () => {
    const client = fakeClient({ "publish-request-decide": () => ({}) });
    const shell = fakeShell();
    const onDone = jest.fn();
    await renderInApp(<PublishCard req={REQ} onDone={onDone} />, { client, shell });
    expect(screen.getByText("Publish request")).toBeTruthy();
    expect(screen.getByText(/wants to publish this to share.example/)).toBeTruthy();
    await allow();
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(client.call).toHaveBeenCalledWith("publish-request-decide", { params: { id: "pq1" }, body: { decision: "allow" } });
    // The copy is out: an allow has no Undo. A request without a reason shows no quote.
    expect(shell.toast).toHaveBeenCalledWith("Published on share.example", undefined, undefined);
    expect(screen.queryByText(/Written by the agent, not verified/)).toBeNull();
  });

  it("gives each answer the room its words need, on a row of its own when both don't fit", async () => {
    await renderInApp(<PublishCard req={{ ...REQ, dest: "person", host: undefined, to: "@mai" }} onDone={jest.fn()} />, {
      client: fakeClient({}),
      shell: fakeShell(),
    });
    await allowable();
    const [deny, allowed] = [screen.getByTestId("publish-deny"), screen.getByTestId("publish-allow")];
    // Both straight in the wrapping row, at least as wide as their words: in a box with "flex: 1" they were cut.
    expect(allowed.parent).toBe(deny.parent);
    expect(deny.parent).toHaveStyle({ flexWrap: "wrap" });
    for (const button of [deny, allowed]) expect(button).toHaveStyle({ flexGrow: 1 });
  });

  it("shows the agent's reason as plain text, marked unchecked", async () => {
    await renderInApp(<PublishCard req={{ ...REQ, reason: "<b>finance</b> asked" }} onDone={jest.fn()} />, {
      client: fakeClient({}),
      shell: fakeShell(),
    });
    expect(screen.getByText("“<b>finance</b> asked”")).toBeTruthy();
    const quiet = { color: colorsFor("light", null).colors.mutedOnFill };
    for (const line of [
      /Written by the agent, not verified/,
      /Anyone with the link/,
      /A public page can't be taken back/,
      /min ago|m ago|5 min/,
    ])
      expect(screen.getByText(line)).toHaveStyle(quiet);
  });

  it("Undo after Don't allow asks again, and says why when it fails", async () => {
    let gone = false;
    const client = fakeClient({
      version: () => ({ features: ["undo-deny"] }),
      "publish-request-decide": () => ({}),
      "publish-request-undo": () => {
        if (gone) throw new PlainError("its CLI was removed");
      },
    });
    const shell = fakeShell();
    const onDone = jest.fn();
    await renderInApp(<PublishCard req={REQ} onDone={onDone} />, { client, shell });
    await fireEvent.press(screen.getByTestId("publish-deny"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Not published.", expect.any(Function), 10_000));
    const undo = shell.toast.mock.lastCall?.[1];
    undo?.();
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(2));
    expect(client.call).toHaveBeenLastCalledWith("publish-request-undo", { params: { id: "pq1" } });
    gone = true;
    undo?.();
    await waitFor(() => expect(shell.toast).toHaveBeenLastCalledWith("Its CLI was removed."));
    expect(onDone).toHaveBeenCalledTimes(2);
  });

  it("names the version and Once or Keeps up to date, and Allow sends that version", async () => {
    const client = fakeClient({ "publish-request-decide": () => ({}) });
    const onDone = jest.fn();
    await renderInApp(<PublishCard req={{ ...REQ, version: 2 }} onDone={onDone} />, { client, shell: fakeShell() });
    expect(screen.getByText("Version 2 · Once")).toBeTruthy();
    await allow();
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(client.call).toHaveBeenCalledWith("publish-request-decide", { params: { id: "pq1" }, body: { decision: "allow", version: 2 } });
  });

  it("says when the copy keeps up to date", async () => {
    await renderInApp(<PublishCard req={{ ...REQ, version: 3, sync: true }} onDone={jest.fn()} />, {
      client: fakeClient({}),
      shell: fakeShell(),
    });
    expect(screen.getByText("Version 3 · Keeps up to date")).toBeTruthy();
  });

  it("says how many pages go public, and nothing about pages without them", async () => {
    const inApp = { client: fakeClient({}), shell: fakeShell() };
    const view = await renderInApp(<PublishCard req={{ ...REQ, version: 2, pages: 5 }} onDone={jest.fn()} />, inApp);
    expect(screen.getByText("All 5 pages are shared, including collapsed parts.")).toBeTruthy();
    await view.unmount();
    await renderInApp(<PublishCard req={{ ...REQ, version: 2 }} onDone={jest.fn()} />, inApp);
    expect(screen.queryByText(/pages are shared/)).toBeNull();
  });

  it("reads the request again when the server refuses the version it showed, and says why", async () => {
    const client = fakeClient({
      "publish-request-decide": () => {
        throw new ApiError("conflict", "this changed while the request waited: it is now version 2", 409);
      },
    });
    const shell = fakeShell();
    const onDone = jest.fn();
    await renderInApp(<PublishCard req={{ ...REQ, version: 1 }} onDone={onDone} />, { client, shell });
    await allow();
    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(screen.getByText(/it is now version 2/i)).toBeTruthy();
    expect(shell.toast).not.toHaveBeenCalled();
  });

  it("a second tap right after a refusal doesn't allow the version that just appeared", async () => {
    const client = fakeClient({
      "publish-request-decide": (o: unknown) => {
        if ((o as { body: { version?: number } }).body.version !== 2) throw new ApiError("conflict", "it is now version 2", 409);
        return {};
      },
    });
    function Screen() {
      const [version, setVersion] = useState(1);
      return <PublishCard req={{ ...REQ, version }} onDone={() => setVersion(2)} />;
    }
    const shell = fakeShell();
    await renderInApp(<Screen />, { client, shell });
    await allowable();
    settle.ms = 60_000;
    await fireEvent.press(screen.getByTestId("publish-allow"));
    await waitFor(() => expect(screen.getByText("Version 2 · Once")).toBeTruthy());
    await waitFor(() => expect(screen.getByTestId("publish-deny")).toBeEnabled());
    await fireEvent.press(screen.getByTestId("publish-allow"));
    expect(client.call).toHaveBeenCalledTimes(1);
    expect(shell.toast).not.toHaveBeenCalled();
  });

  it("can't be allowed right after it moved up into the place of an answered card", async () => {
    const card = (above: number) => <PublishCard req={{ ...REQ, version: 1 }} above={above} onDone={jest.fn()} />;
    let up: () => void = () => undefined;
    function Screen() {
      const [above, setAbove] = useState(1);
      up = () => setAbove(0);
      return card(above);
    }
    await renderInApp(<Screen />, { client: fakeClient({}), shell: fakeShell() });
    await allowable();
    settle.ms = 60_000;
    await act(async () => up());
    expect(screen.getByTestId("publish-allow")).toBeDisabled();
  });

  it("doesn't promise a version to a person when the server names none", async () => {
    await renderInApp(<PublishCard req={{ ...REQ, dest: "person", host: undefined, to: "@mai" }} onDone={jest.fn()} />, {
      client: fakeClient({}),
      shell: fakeShell(),
    });
    expect(screen.queryByText(/this version/)).toBeNull();
    expect(screen.getByText("Latest version · Once")).toBeTruthy();
  });

  it("says when Undo came so late that the agent may have heard the no", async () => {
    const client = fakeClient({
      version: () => ({ features: ["undo-deny"] }),
      "publish-request-decide": () => ({}),
      "publish-request-undo": () => ({}),
    });
    const shell = fakeShell();
    await renderInApp(<PublishCard req={REQ} onDone={jest.fn()} />, { client, shell });
    const start = Date.now();
    const now = jest.spyOn(Date, "now").mockReturnValue(start);
    await fireEvent.press(screen.getByTestId("publish-deny"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Not published.", expect.any(Function), 10_000));
    now.mockReturnValue(start + 14_000);
    shell.toast.mock.lastCall?.[1]?.();
    await waitFor(() =>
      expect(shell.toast).toHaveBeenLastCalledWith(
        "It waits for you again. Claude Code may have heard no already, so tell it to ask again",
      ),
    );
    now.mockRestore();
  });

  it("offers no Undo on a server that has none", async () => {
    const client = fakeClient({ version: () => ({ server: "0.3.1" }), "publish-request-decide": () => ({}) });
    const shell = fakeShell();
    await renderInApp(<PublishCard req={REQ} onDone={jest.fn()} />, { client, shell });
    await fireEvent.press(screen.getByTestId("publish-deny"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Not published.", undefined, undefined));
  });

  it("says just now for a request made this minute", async () => {
    const client = fakeClient({});
    await renderInApp(<PublishCard req={{ ...REQ, created_at: Date.now() }} onDone={jest.fn()} />, { client, shell: fakeShell() });
    expect(screen.getByText("just now")).toBeTruthy();
  });

  it("denies, and shows an error when the answer fails", async () => {
    const client = fakeClient({
      "publish-request-decide": () => {
        throw new PlainError("gone");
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
    expect((await screen.findByText("Gone.")).props.accessibilityLiveRegion).toBe("polite");
  });

  describe("a send, with @names", () => {
    const SEND: PublishRequest = { ...REQ, dest: "person", host_id: undefined, host: undefined, to: "@mai.tran", version: 3 };
    const people = () => ({ handle: "", people_field: "known", suggested: "long.dinh", suggested_from: "email" });

    it("says as whom it goes out, and Allow takes the name with it", async () => {
      const client = fakeClient({ people, "publish-request-decide": () => ({}) });
      const onDone = jest.fn();
      await renderInApp(<PublishCard req={SEND} onDone={onDone} />, { client, shell: fakeShell() });
      expect(await screen.findByText("It goes out as @long.dinh")).toBeTruthy();
      await allow();
      await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
      expect(client.call).toHaveBeenCalledWith("publish-request-decide", {
        params: { id: "pq1" },
        body: { decision: "allow", version: 3, as: "long.dinh" },
      });
    });

    it("can't be allowed right after the line came and moved the buttons", async () => {
      let answer: (v: unknown) => void = () => undefined;
      const client = fakeClient({ people: () => new Promise((r) => (answer = r)) });
      await renderInApp(<PublishCard req={SEND} onDone={jest.fn()} />, { client, shell: fakeShell() });
      await allowable();
      settle.ms = 60_000;
      await act(async () => answer(people()));
      expect(screen.getByText("It goes out as @long.dinh")).toBeTruthy();
      expect(screen.getByTestId("publish-allow")).toBeDisabled();
    });

    it("asks the source a send goes through", async () => {
      const client = fakeClient({ "share-host-handle": () => ({ suggested: "long", server: "work.test" }) });
      await renderInApp(<PublishCard req={{ ...SEND, host_id: "h1", host: "work.test" }} onDone={jest.fn()} />, { client });
      expect(await screen.findByText("It goes out as @long on work.test")).toBeTruthy();
      expect(client.call).toHaveBeenCalledWith("share-host-handle", { params: { id: "h1" } });
    });

    it("sends nothing and keeps the card when the name is not free", async () => {
      const client = fakeClient({
        people,
        "publish-request-decide": () => {
          throw new ApiError("conflict", "x", 409, undefined, undefined, { reason: "handle_not_free", free: ["long.47"] });
        },
      });
      const shell = fakeShell();
      const onDone = jest.fn();
      await renderInApp(<PublishCard req={SEND} onDone={onDone} />, { client, shell });
      await screen.findByTestId("seen-as");
      await allow();
      expect(await screen.findByText("@long.dinh isn't available.")).toBeTruthy();
      expect(onDone).not.toHaveBeenCalled();
      expect(shell.toast).not.toHaveBeenCalled();
    });

    it("can't be allowed right after the line said something that moved the buttons", async () => {
      const client = fakeClient({
        people,
        "publish-request-decide": () => {
          throw new ApiError("conflict", "x", 409, undefined, undefined, { reason: "handle_not_free", free: ["long.47"] });
        },
      });
      await renderInApp(<PublishCard req={SEND} onDone={jest.fn()} />, { client, shell: fakeShell() });
      await screen.findByTestId("seen-as");
      await fireEvent.press(screen.getByRole("button", { name: "Change @long.dinh" }));
      await waitFor(() => expect(screen.getByTestId("publish-allow")).toBeEnabled());
      settle.ms = 60_000;
      await fireEvent.press(screen.getByTestId("publish-allow"));
      expect(await screen.findByText("@long.dinh isn't available.")).toBeTruthy();
      await waitFor(() => expect(screen.getByTestId("publish-allow")).toBeDisabled());
    });

    it("makes no name live with Don't allow, and has no line for a public link", async () => {
      const client = fakeClient({ people, "publish-request-decide": () => ({}), version: () => ({ features: [] }) });
      const view = await renderInApp(<PublishCard req={SEND} onDone={jest.fn()} />, { client, shell: fakeShell() });
      await screen.findByTestId("seen-as");
      await fireEvent.press(screen.getByTestId("publish-deny"));
      await waitFor(() =>
        expect(client.call).toHaveBeenCalledWith("publish-request-decide", { params: { id: "pq1" }, body: { decision: "deny" } }),
      );
      await view.unmount();
      client.call.mockClear();
      await renderInApp(<PublishCard req={REQ} onDone={jest.fn()} />, { client, shell: fakeShell() });
      expect(client.call).not.toHaveBeenCalled();
    });

    it("can't be allowed again right after the line says that your live name is another one", async () => {
      let live = "first";
      const client = fakeClient({
        people: () => ({ people_field: "known", handle: live }),
        "publish-request-decide": () => {
          live = "second";
          throw new ApiError("conflict", "x", 409, undefined, undefined, { reason: "handle_changed", free: [live] });
        },
      });
      await renderInApp(<PublishCard req={SEND} onDone={jest.fn()} />, { client, shell: fakeShell() });
      await allowable();
      settle.ms = 60_000;
      await fireEvent.press(screen.getByTestId("publish-allow"));
      expect(await screen.findByText("You're @second here now. Press again.")).toBeTruthy();
      await waitFor(() => expect(screen.getByTestId("publish-deny")).toBeEnabled());
      expect(screen.getByTestId("publish-allow")).toBeDisabled();
    });
  });
});
