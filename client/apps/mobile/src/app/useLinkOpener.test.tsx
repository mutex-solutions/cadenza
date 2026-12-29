import { expect, it, jest } from "@jest/globals";
import { act, render, waitFor } from "@testing-library/react-native";
import { modalTurns } from "../lib/modalTurns";
import { aSource, shellOf } from "../test/shellSources";
import * as WebBrowser from "expo-web-browser";
import { fakeClient } from "../test/artifact";
import { sendsOnTo } from "../test/sendsOnTo";
import { useLinkOpener } from "./useLinkOpener";

jest.mock("expo-web-browser", () => ({ openBrowserAsync: jest.fn(async () => undefined) }));

it("says that a sign-in for a link is on the way to something, so that it asks nothing else", async () => {
  const { Wrapper, shell } = shellOf([aSource("https://home.test")]);
  const ref: { open?: (text: string) => boolean } = {};
  function Probe() {
    ref.open = useLinkOpener().open;
    return null;
  }
  await render(
    <Wrapper>
      <Probe />
    </Wrapper>,
  );
  await act(async () => void ref.open?.("https://home.test/a/a_81"));
  expect(shell.nav).toHaveBeenCalledWith({
    type: "push",
    screen: { name: "add-source", url: "https://home.test", toOpen: true, link: "https://home.test/a/a_81" },
  });
  expect(jest.mocked(shell.nav)).toHaveBeenCalledTimes(1);
});

it("opens a link to somebody's artifact in the app where the server shares artifacts, else its web page, and remembers neither", async () => {
  const link = "https://home.test/l/tok_12345";
  for (const features of [["share"], []]) {
    const turn = jest.spyOn(modalTurns, "system");
    const opened = jest.fn();
    const client = fakeClient({ version: () => ({ features }) });
    const { Wrapper, shell } = shellOf([aSource("https://home.test")], {
      signedIn: ["home.test"],
      client,
      over: { recent: { opened } as never },
    });
    const ref: { open?: (text: string) => boolean } = {};
    function Probe() {
      ref.open = useLinkOpener().open;
      return null;
    }
    await render(
      <Wrapper>
        <Probe />
      </Wrapper>,
    );
    await act(async () => void ref.open?.(link));
    if (features.length)
      expect(shell.nav).toHaveBeenCalledWith({
        type: "push",
        screen: { name: "share-door", source: "home.test", origin: "https://home.test", token: "tok_12345" },
      });
    else expect(shell.nav).not.toHaveBeenCalled();
    expect(jest.mocked(WebBrowser.openBrowserAsync).mock.calls).toEqual(features.length ? [] : [[link]]);
    // On iOS the browser takes its turn after a sheet.
    expect(turn).toHaveBeenCalledTimes(features.length ? 0 : 1);
    turn.mockRestore();
    expect(opened).not.toHaveBeenCalled();
  }
});

it("names a public page by the one answer that was checked, and asks nothing where a second one would lead", async () => {
  const link = "https://pages.test/p/abcd1234";
  const asked: string[] = [];
  const real = globalThis.XMLHttpRequest;
  globalThis.XMLHttpRequest = sendsOnTo(asked, "http://127.0.0.1:9000/x") as never;
  const fetch = jest.spyOn(globalThis, "fetch").mockImplementation(async (at) => {
    asked.push(String(at));
    return new Response("<title>Notes · Cadenza</title>");
  });
  try {
    const recent = { opened: jest.fn(), retitle: jest.fn() };
    const { Wrapper } = shellOf([aSource("https://home.test")], { over: { recent: recent as never } });
    let open!: (text: string) => boolean;
    function Probe() {
      open = useLinkOpener().open;
      return null;
    }
    await render(
      <Wrapper>
        <Probe />
      </Wrapper>,
    );
    await act(async () => void open(link));
    await waitFor(() => expect(recent.retitle).toHaveBeenCalled());
    expect(asked).toEqual([link]);
    expect(recent.retitle).toHaveBeenCalledWith(link, "Notes");
  } finally {
    fetch.mockRestore();
    globalThis.XMLHttpRequest = real;
  }
});

async function pendingShare(features: string[]) {
  let finish!: () => void;
  const version = new Promise<void>((resolve) => (finish = resolve));
  const client = fakeClient({
    version: async () => {
      await version;
      return { features };
    },
  });
  const { Wrapper, shell } = shellOf([aSource("https://home.test")], { signedIn: ["home.test"], client });
  let open!: (text: string) => boolean;
  function Probe() {
    open = useLinkOpener().open;
    return null;
  }
  const view = await render(
    <Wrapper>
      <Probe />
    </Wrapper>,
  );
  await act(async () => void open("https://home.test/l/tok_12345"));
  return { open, shell, view, finish };
}

it("does not cover a newer artifact link when a Share feature check finishes late", async () => {
  const { open, shell, finish } = await pendingShare(["share"]);
  await act(async () => void open("https://home.test/a/a_81"));
  expect(shell.nav).toHaveBeenCalledTimes(1);
  await act(async () => finish());
  expect(shell.nav).toHaveBeenLastCalledWith(expect.objectContaining({ type: "open", id: "a_81" }));
});

it("does not open the browser after leaving when a Share feature check finishes late", async () => {
  const { view, shell, finish } = await pendingShare([]);
  await view.unmount();
  jest.mocked(WebBrowser.openBrowserAsync).mockClear();
  await act(async () => finish());
  expect(WebBrowser.openBrowserAsync).not.toHaveBeenCalled();
  expect(shell.nav).not.toHaveBeenCalled();
});
