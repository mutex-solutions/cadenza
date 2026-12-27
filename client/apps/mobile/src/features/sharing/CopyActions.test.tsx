import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { CopyWords } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { fakeClient, renderInApp } from "../../test/artifact";
import { tap, withClock } from "../../test/tap";
import { CopyActions } from "./CopyActions";

const WORDS = { status: "", where: "on Cadenza Hosted", removeAsk: "Remove the copy from Cadenza Hosted? The link stops working." };

function copy(over: Partial<SentCopy> = {}): SentCopy {
  return {
    id: "c1",
    artifact_id: "t1",
    title: "Plan",
    audience: "public",
    version: 1,
    behind: 0,
    sync: "manual",
    state: "live",
    created_at: 0,
    updated_at: 0,
    ...over,
  };
}

function setup(c: SentCopy, fail = false, words: CopyWords = WORDS) {
  const client = fakeClient({
    "copy-sync": () => ({}),
    "copy-update": () => ({}),
    "copy-publish": () => ({}),
    "copy-send": () => ({}),
    "share-host-handle": () => ({ server: "w.dev", handle: "long.dinh" }),
    "copy-remove": () => {
      if (fail) throw new PlainError("The source is unreachable");
      return {};
    },
  });
  const onChanged = jest.fn();
  return { client, onChanged, ui: <CopyActions copy={c} words={words} onChanged={onChanged} /> };
}

describe("CopyActions", () => {
  it("asks once more after a double tap on Unpublish: only a later tap answers", async () => {
    const s = setup(copy());
    await withClock(async (later) => {
      await renderInApp(s.ui, s);
      later(5000);
      await tap(screen.getByRole("button", { name: "Unpublish: the copy on Cadenza Hosted" }));
      later(300);
      await tap(screen.getByTestId("copy-remove-yes"));
      expect(s.client.call).not.toHaveBeenCalled();
      later(200);
      await tap(screen.getByTestId("copy-remove-yes"));
      expect(s.client.call).toHaveBeenCalledWith("copy-remove", { params: { id: "c1" } });
    });
  });

  it("does not offer sync for a copy link", async () => {
    const s = setup(copy({ audience: "link" }));
    await renderInApp(s.ui, s);
    expect(screen.queryByRole("switch")).toBeNull();
  });

  it("turns Keep up to date on and off with one switch, and has no Update for a current copy", async () => {
    const s = setup(copy({ sync: "auto" }));
    await renderInApp(s.ui, s);
    expect(screen.queryByText(/^Update to version/)).toBeNull();
    await fireEvent.press(
      screen.getByRole("switch", { name: "Keep the copy on Cadenza Hosted up to date, New versions go to the copy on their own." }),
    );
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-sync", { params: { id: "c1" }, body: { sync: false } }));
    await waitFor(() => expect(s.onChanged).toHaveBeenCalledTimes(1));
  });

  it("updates a copy that is behind, and asks before Keep up to date updates it", async () => {
    const s = setup(copy({ behind: 2 }));
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByText("Update to version 3"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-update", { params: { id: "c1" } }));
    await fireEvent.press(screen.getByText("New versions go to the copy on their own."));
    expect(screen.getByText("Keep up to date will update this copy to version 3.")).toBeTruthy();
    expect(s.client.call).not.toHaveBeenCalledWith("copy-sync", expect.anything());
    await fireEvent.press(screen.getByText("Turn on"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-sync", { params: { id: "c1" }, body: { sync: true } }));
  });

  it("asks before removing; Cancel keeps the copy", async () => {
    const s = setup(copy());
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Unpublish: the copy on Cadenza Hosted" }));
    expect(screen.getByText(WORDS.removeAsk)).toBeTruthy();
    await fireEvent.press(screen.getByText("Cancel"));
    expect(screen.queryByText(WORDS.removeAsk)).toBeNull();
    expect(s.client.call).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Unpublish: the copy on Cadenza Hosted" }));
    await fireEvent.press(screen.getByTestId("copy-remove-yes"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-remove", { params: { id: "c1" } }));
  });

  it("unpublishes a public page, and takes a copy back from a person", async () => {
    const link = setup(copy());
    const shown = await renderInApp(link.ui, link);
    expect(screen.getByText("Unpublish")).toBeTruthy();
    await shown.unmount();
    const person = setup(copy({ audience: "person", to: "@bao" }));
    await renderInApp(person.ui, person);
    expect(screen.getByText("Take back")).toBeTruthy();
  });

  it("offers only Unpublish once its source is not connected any more", async () => {
    const s = setup(copy({ behind: 2 }), false, { ...WORDS, disconnected: true });
    await renderInApp(s.ui, s);
    expect(screen.getByText("Unpublish")).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByText(/^Update to version/)).toBeNull();
  });

  it("offers to try again, or unpublish, a copy that was not confirmed", async () => {
    const s = setup(copy({ behind: 2, host_id: "h1", state: "unconfirmed" }), false, { ...WORDS, unconfirmed: true });
    await renderInApp(s.ui, s);
    expect(screen.getByText("Unpublish")).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByText(/^Update to version/)).toBeNull();
    await fireEvent.press(screen.getByText("Try again"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-publish", {
        params: { id: "t1" },
        body: { host_id: "h1", sync: false, version: 1 },
      }),
    );
    await waitFor(() => expect(s.onChanged).toHaveBeenCalledTimes(1));
  });

  it("shares a person's copy again under the @name of its source", async () => {
    const s = setup(copy({ host_id: "h1", audience: "person", to: "@mai", state: "unconfirmed" }), false, { ...WORDS, unconfirmed: true });
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByText("Try again"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-send", {
        params: { id: "t1" },
        body: { to: "@mai", host_id: "h1", sync: false, version: 1, as: "long.dinh" },
      }),
    );
  });

  it("says why when it can't", async () => {
    const s = setup(copy(), true);
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Unpublish: the copy on Cadenza Hosted" }));
    await fireEvent.press(screen.getByTestId("copy-remove-yes"));
    expect(await screen.findByText(/The source is unreachable/)).toBeTruthy();
    expect(s.onChanged).not.toHaveBeenCalled();
  });

  it("offers Update now while a canvas's copy waits for quiet minutes, also with no newer version yet", async () => {
    const s = setup(copy({ sync: "auto", waits_until: Date.now() + 60_000 }));
    await renderInApp(s.ui, s);
    expect(screen.getByText("Updates 10 min after the last change.")).toBeTruthy();
    await fireEvent.press(screen.getByText("Update now"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-update", { params: { id: "c1" } }));
  });
});

it("warns before resuming a paused copy", async () => {
  const s = setup(copy({ sync_paused: true }));
  await renderInApp(s.ui, s);
  expect(screen.getByText(/their edits go there too/i)).toBeTruthy();
});
