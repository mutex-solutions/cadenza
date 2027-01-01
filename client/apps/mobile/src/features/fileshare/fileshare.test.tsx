import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { Platform, StyleSheet, type ViewStyle } from "react-native";
import { uploadFiles, PlainError } from "@cadenza/app-transport";
import { pickFiles, readFiles } from "../../native/files";
import { downloadToShare, shareFile, writeToShare } from "../../native/shareFile";
import { textAt } from "../../test/textSize";
import { phoneAnswer } from "../../test/phoneAnswer";
import { fakeClient, fakeShell, inApp, renderInApp } from "../../test/artifact";
import { ExportSheet } from "./ExportSheet";
import { OpenFileSheet } from "./OpenFileSheet";
import { SaveCopySheet } from "./SaveCopySheet";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/shareFile", () => ({
  downloadToShare: jest.fn(async () => "file:///cache/plan.cadenza"),
  writeToShare: jest.fn(async () => "file:///cache/plan.cadenza"),
  shareFile: jest.fn(async () => undefined),
}));
jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<typeof import("@cadenza/app-transport")>("@cadenza/app-transport"),
  uploadFiles: jest.fn(),
}));

const REF = { sha256: "ab", name: "plan.cadenza", type: "application/octet-stream", size: 10 };
const SENDER = { name: "Mai Tran", fingerprint: "MT-12", new: true };

beforeEach(() => {
  jest.clearAllMocks();
  jest.spyOn(globalThis, "fetch").mockImplementation(async () => phoneAnswer(["P"], { status: 206 }));
});

afterEach(() => {
  jest.restoreAllMocks();
});

describe("ExportSheet", () => {
  const exported = () =>
    fakeClient({ "artifact-export": () => ({ file: REF, url: "https://cz.test/dl/x", sender_name: "Me", version: 1, note: "" }) });

  it("exports the latest version and hands the file itself to the share sheet, not a link", async () => {
    const client = exported();
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client, shell: fakeShell() });
    expect(screen.getByText("plan.cadenza").props.numberOfLines).toBeUndefined();
    await fireEvent.press(screen.getByTestId("export-save"));
    await waitFor(() => expect(shareFile).toHaveBeenCalledWith("file:///cache/plan.cadenza", "plan.cadenza"));
    expect(writeToShare).toHaveBeenCalledWith(new TextEncoder().encode("P"), "plan.cadenza");
    // Read by the app itself, which looks at each address on the way.
    expect(jest.mocked(globalThis.fetch).mock.calls.map(([url, init]) => [url, init?.redirect])).toEqual([
      ["https://cz.test/dl/x", "manual"],
    ]);
    expect(downloadToShare).not.toHaveBeenCalled();
    expect(client.call).toHaveBeenCalledWith("artifact-export", { params: { id: "t1" }, body: {} });
  });

  it("asks for the name the file shows, and leaves it to the last one when it is empty", async () => {
    const client = exported();
    const asked = () => client.call.mock.calls.filter(([name]) => name === "artifact-export").map(([, x]) => (x as { body: unknown }).body);
    await renderInApp(<ExportSheet id="t1" title="Plan" version={2} onClose={jest.fn()} />, { client, shell: fakeShell() });
    const save = async (times: number) => {
      await fireEvent.press(screen.getByTestId("export-save"));
      await waitFor(() => expect(shareFile).toHaveBeenCalledTimes(times));
    };
    const field = screen.getByLabelText("Your name (kept from last time if empty)");
    await save(1);
    await fireEvent.changeText(field, " Mai Tra\u0302\u0300n ");
    await save(2);
    // The same file again, not another.
    await save(3);
    await fireEvent.changeText(field, "Mai");
    await save(4);
    expect(asked()).toEqual([{ version: 2 }, { sender_name: "Mai Tr\u1ea7n", version: 2 }, { sender_name: "Mai", version: 2 }]);
  });

  it.each([
    ["ios", /AirDrop, email, chat\. Whoever/],
    ["android", /like: email, chat\. Whoever/],
  ] as const)("on %s names ways to send that the phone has", async (os, ways) => {
    jest.replaceProperty(Platform, "OS", os);
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client: exported(), shell: fakeShell() });
    expect(screen.getByText(ways)).toBeTruthy();
  });

  it("keeps the letters of the title's language in the file's name", async () => {
    await renderInApp(<ExportSheet id="t1" title="Kế hoạch" onClose={jest.fn()} />, { client: exported(), shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    await waitFor(() => expect(writeToShare).toHaveBeenCalledWith(expect.anything(), "kế-hoạch.cadenza"));
  });

  it("names the version shown and exports that one", async () => {
    const client = exported();
    await renderInApp(<ExportSheet id="t1" title="Plan" version={2} onClose={jest.fn()} />, { client, shell: fakeShell() });
    expect(screen.getByText(/Version 2/)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("export-save"));
    await waitFor(() => expect(shareFile).toHaveBeenCalled());
    expect(client.call).toHaveBeenCalledWith("artifact-export", { params: { id: "t1" }, body: { version: 2 } });
  });

  it("is not busy while the share sheet is up, however long it stays", async () => {
    jest.mocked(shareFile).mockReturnValueOnce(new Promise<void>(() => undefined));
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client: exported(), shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    await waitFor(() => expect(shareFile).toHaveBeenCalled());
    expect(screen.getByTestId("export-save").props.accessibilityState).toMatchObject({ busy: false, disabled: false });
  });

  it("fetches nothing from an address that is not the source's to give", async () => {
    jest.mocked(downloadToShare).mockClear();
    const client = fakeClient({ "artifact-export": () => ({ file: REF, url: "http://127.0.0.1:9000/x", version: 1 }) });
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client, shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    expect(await screen.findByText("Couldn't download the file. Try again.")).toBeTruthy();
    expect(downloadToShare).not.toHaveBeenCalled();
    expect(writeToShare).not.toHaveBeenCalled();
  });

  it("fetches nothing from an address the source's link is sent on to when that isn't the source's", async () => {
    const asked = jest.mocked(globalThis.fetch);
    asked.mockImplementation(async () => new Response(null, { status: 302, headers: { location: "http://127.0.0.1:9000/x" } }));
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client: exported(), shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    expect(await screen.findByText("Couldn't download the file. Try again.")).toBeTruthy();
    expect(asked.mock.calls.map(([url, init]) => [url, init?.redirect])).toEqual([["https://cz.test/dl/x", "manual"]]);
    expect(downloadToShare).not.toHaveBeenCalled();
    expect(writeToShare).not.toHaveBeenCalled();
  });

  it("fetches nothing from a place the source says it has no files at", async () => {
    const client = fakeClient({
      version: () => ({ links_at: { files: ["https://files.test"], pages: [] } }),
      "artifact-export": () => ({ file: REF, url: "https://other.test/x", version: 1 }),
    });
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client, shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    expect(await screen.findByText(/Couldn't download the file/)).toBeTruthy();
    expect(downloadToShare).not.toHaveBeenCalled();
    expect(writeToShare).not.toHaveBeenCalled();
  });

  it("says why when the file can't be downloaded", async () => {
    jest.mocked(writeToShare).mockRejectedValueOnce(new PlainError("Download failed"));
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client: exported(), shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    expect(await screen.findByText("Download failed.")).toBeTruthy();
    expect(shareFile).not.toHaveBeenCalled();
  });

  it("leaves a big file to the phone's own download, from where it is", async () => {
    const big = { ...REF, size: 17 * 1024 * 1024 };
    const client = fakeClient({ "artifact-export": () => ({ file: big, url: "https://cz.test/dl/x", version: 1 }) });
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client, shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    await waitFor(() => expect(shareFile).toHaveBeenCalled());
    expect(downloadToShare).toHaveBeenCalledWith("https://cz.test/dl/x", "plan.cadenza");
    expect(writeToShare).not.toHaveBeenCalled();
  });

  it("leaves a file that turns out big to the phone's own download too, whatever the source said", async () => {
    const part = "P".repeat(6 * 1024 * 1024);
    const answer = phoneAnswer([part, part, part, part, part]);
    jest.mocked(globalThis.fetch).mockImplementationOnce(async () => answer);
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client: exported(), shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    await waitFor(() => expect(shareFile).toHaveBeenCalled());
    expect(answer.told()).toBe(3);
    expect(downloadToShare).toHaveBeenCalledWith("https://cz.test/dl/x", "plan.cadenza");
    expect(writeToShare).not.toHaveBeenCalled();
  });

  it("says why when the file can't be shared", async () => {
    jest.mocked(shareFile).mockRejectedValueOnce(new PlainError("Sharing is not available"));
    await renderInApp(<ExportSheet id="t1" title="Plan" onClose={jest.fn()} />, { client: exported(), shell: fakeShell() });
    await fireEvent.press(screen.getByTestId("export-save"));
    expect(await screen.findByText("Sharing is not available.")).toBeTruthy();
  });
});

/** One signed-in source, src1, that answers with this client. */
const oneSource = (client: ReturnType<typeof fakeClient>) => {
  const shell = fakeShell();
  const source = { id: "src1", name: "Home", url: "https://cadenza.test", addedAt: 0 };
  Object.assign(shell.sources, { list: [source], conns: { src1: { source, signedIn: true, client } } });
  return shell;
};

describe("OpenFileSheet", () => {
  it("closes when no file was chosen", async () => {
    jest.mocked(pickFiles).mockResolvedValueOnce([]);
    const onClose = jest.fn();
    await renderInApp(<OpenFileSheet visible from="src1" onClose={onClose} />, { shell: oneSource(fakeClient({})) });
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    expect(screen.queryByText("Choose a .cadenza file.")).toBeNull();
    expect(readFiles).not.toHaveBeenCalled();
    expect(uploadFiles).not.toHaveBeenCalled();
  });

  it("stays and explains a wrong file before reading or uploading it", async () => {
    jest.mocked(pickFiles).mockResolvedValueOnce([{ uri: "f", name: "plan.txt", type: "text/plain" }]);
    const onClose = jest.fn();
    await renderInApp(<OpenFileSheet visible from="src1" onClose={onClose} />, { shell: oneSource(fakeClient({})) });
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    expect(screen.getByText("Choose a .cadenza file.")).toBeTruthy();
    expect(onClose).not.toHaveBeenCalled();
    expect(readFiles).not.toHaveBeenCalled();
    expect(uploadFiles).not.toHaveBeenCalled();
  });

  it("opens a file from someone known at once", async () => {
    jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
    jest.mocked(readFiles).mockResolvedValue([]);
    jest.mocked(uploadFiles).mockResolvedValue([REF]);
    const client = fakeClient({
      "artifact-file-open": () => ({ status: "opened", title: "Plan", version: 1, files: 0, sender: SENDER, artifact_id: "t9" }),
    });
    const shell = oneSource(client);
    await renderInApp(<OpenFileSheet visible from="src1" onClose={jest.fn()} />, { shell });
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t9" }));
    expect(shell.sources.library.returned).toHaveBeenCalledWith("src1", "t9");
  });

  it("asks before opening a file from someone new", async () => {
    jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
    jest.mocked(readFiles).mockResolvedValue([]);
    jest.mocked(uploadFiles).mockResolvedValue([REF]);
    const client = fakeClient({
      "artifact-file-open": (o) =>
        (o as { body: { accept: boolean } }).body.accept
          ? { status: "opened", title: "Plan", version: 1, files: 0, sender: SENDER, artifact_id: "t9" }
          : { status: "new_sender", title: "Plan", version: 2, files: 1, sender: SENDER },
    });
    const shell = oneSource(client);
    await renderInApp(<OpenFileSheet visible from="src1" onClose={jest.fn()} />, { shell });
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    expect(await screen.findByText(/is new to you/)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("open-file-accept"));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t9" }));
  });
});

it.each([
  ["on one line", `Plan\n\n\u202eB  \u2028${"c".repeat(5000)}`, /They sent “Plan B c{200,400}” \(v2, 1 file\)\.$/],
  ["up to a whole character", `a${"🇻🇳".repeat(500)}`, /They sent “a(🇻🇳){200,400}” \(v2, 1 file\)\.$/],
])("shows a title from someone new %s", async (_, title, shown) => {
  jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
  jest.mocked(readFiles).mockResolvedValue([]);
  jest.mocked(uploadFiles).mockResolvedValue([REF]);
  const client = fakeClient({ "artifact-file-open": () => ({ status: "new_sender", title, version: 2, files: 1, sender: SENDER }) });
  await renderInApp(<OpenFileSheet visible from="src1" onClose={jest.fn()} />, { shell: oneSource(client) });
  await fireEvent.press(screen.getByTestId("open-file-choose"));
  expect(await screen.findByText(shown)).toBeTruthy();
});

it.each([
  ["you have already", { status: "have", have: { artifact_id: "t9", title: "Plan", version: 1 } }, "open-file-add"],
  ["from someone new", { status: "new_sender" }, "open-file-accept"],
])("puts the two buttons for a file %s under each other with the largest text, and only then", async (_, says, button) => {
  jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
  jest.mocked(readFiles).mockResolvedValue([]);
  jest.mocked(uploadFiles).mockResolvedValue([REF]);
  const client = fakeClient({ "artifact-file-open": () => ({ title: "Plan", version: 2, files: 1, sender: SENDER, ...says }) });
  const styleOf = (el: { props: { style?: unknown } } | null) => StyleSheet.flatten(el!.props.style as ViewStyle) ?? {};
  for (const [size, direction, flex] of [
    [1.94, "row", 1],
    [3.12, "column", undefined],
  ] as const) {
    textAt(size);
    await renderInApp(<OpenFileSheet visible from="src1" onClose={jest.fn()} />, { shell: oneSource(client) });
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    const half = (await screen.findByTestId(button)).parent;
    expect([styleOf(half)?.flex, styleOf(half!.parent).flexDirection]).toEqual([flex, direction]);
    await screen.unmount();
  }
  textAt(2);
});

describe("where a .cadenza file opens", () => {
  /** The sheet with these signed in, and what each was asked. */
  const clients = { Home: fakeClient({}), Work: fakeClient({}), New: fakeClient({}) };
  type Name = keyof typeof clients;
  const withSources = (from: Name, ...names: Name[]) => {
    const list = names.map((name) => ({ id: name, name, url: `https://${name}.test`, addedAt: 0 }));
    const conns = Object.fromEntries(list.map((s) => [s.id, { source: s, signedIn: true, client: clients[s.name as Name] }]));
    return [
      <OpenFileSheet key="open" visible from={from} onClose={jest.fn()} />,
      { shell: fakeShell({ sources: { list, conns } as never }) },
    ] as const;
  };
  const nothingGoes = async () => {
    expect(screen.getByText("Choose a server.")).toBeTruthy();
    expect(screen.getByTestId("open-file-choose")).toBeDisabled();
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    expect(uploadFiles).not.toHaveBeenCalled();
  };

  it("can be changed for this file, until it is on its way", async () => {
    jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
    jest.mocked(readFiles).mockResolvedValue([]);
    jest.mocked(uploadFiles).mockReturnValue(new Promise(() => undefined));
    await renderInApp(...withSources("Home", "Home", "Work"));
    expect(screen.getByRole("radio", { name: "Home" })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: "Work" }));
    expect(screen.getByText(/in Work\./)).toBeTruthy();
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    expect(screen.queryByRole("radio")).toBeNull();
    await waitFor(() => expect(uploadFiles).toHaveBeenCalledWith(clients.Work, [], expect.anything()));
  });

  it("is only named with one source", async () => {
    await renderInApp(...withSources("Home", "Home"));
    expect(screen.getByText(/in Home\./)).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
  });

  it("is asked for again after the source signed out, also when it is back", async () => {
    const view = await renderInApp(...withSources("Work", "Home", "Work"));
    await view.rerender(inApp(...withSources("Work", "Home")));
    expect(screen.getByRole("radio", { name: "Home" })).not.toBeChecked();
    await nothingGoes();
    await view.rerender(inApp(...withSources("Work", "Home", "Work")));
    expect(screen.getByRole("radio", { name: "Work" })).not.toBeChecked();
    await nothingGoes();
  });

  it("stays the same when another source comes before it", async () => {
    const view = await renderInApp(...withSources("Home", "Home"));
    await view.rerender(inApp(...withSources("Home", "New", "Home")));
    expect(screen.getByRole("radio", { name: "Home" })).toBeChecked();
    expect(screen.getByTestId("open-file-choose")).toBeEnabled();
  });

  it("asks nothing more about a file whose source signed out: it is chosen again for another", async () => {
    jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
    jest.mocked(readFiles).mockResolvedValue([]);
    jest.mocked(uploadFiles).mockResolvedValue([REF]);
    clients.Work.call.mockImplementation(async (name) =>
      name === "artifact-file-open" ? { status: "new_sender", title: "Plan", version: 2, files: 1, sender: SENDER } : {},
    );
    const view = await renderInApp(...withSources("Work", "Home", "Work"));
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    expect(await screen.findByTestId("open-file-accept")).toBeTruthy();
    await view.rerender(inApp(...withSources("Work", "Home")));
    expect(screen.queryByTestId("open-file-accept")).toBeNull();
    await fireEvent.press(screen.getByRole("radio", { name: "Home" }));
    expect(screen.queryByTestId("open-file-accept")).toBeNull();
    expect(screen.getByTestId("open-file-choose")).toBeEnabled();
    expect(clients.Home.call).not.toHaveBeenCalled();
  });
});

describe("OpenFileSheet with a file you already have", () => {
  const have = { artifact_id: "t3", title: "My plan", version: 1 };

  async function pickOneYouHave() {
    jest.mocked(pickFiles).mockResolvedValue([{ uri: "f", name: "plan.cadenza", type: "application/octet-stream" }]);
    jest.mocked(readFiles).mockResolvedValue([]);
    jest.mocked(uploadFiles).mockResolvedValue([REF]);
    const file = { title: "Plan", version: 2, files: 0, sender: { ...SENDER, new: false } };
    const client = fakeClient({
      "artifact-file-open": (o) =>
        (o as { body: { check: boolean } }).body.check
          ? { ...file, status: "have_it", have }
          : { ...file, status: "opened", artifact_id: "t9" },
    });
    const shell = oneSource(client);
    await renderInApp(<OpenFileSheet visible from="src1" onClose={jest.fn()} />, { shell });
    await fireEvent.press(screen.getByTestId("open-file-choose"));
    expect(await screen.findByText("You already have this: My plan (v1). This file contains v2.")).toBeTruthy();
    return { client, shell };
  }

  it("opens the one you have, and adds nothing", async () => {
    const { client, shell } = await pickOneYouHave();
    await fireEvent.press(screen.getByRole("button", { name: "Open" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t3" });
    expect(client.call).toHaveBeenCalledTimes(1);
  });

  it("adds it anyway", async () => {
    const { client, shell } = await pickOneYouHave();
    await fireEvent.press(screen.getByRole("button", { name: "Add anyway" }));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t9" }));
    expect(client.call).toHaveBeenLastCalledWith("artifact-file-open", { body: { file: REF, accept: true, check: false } });
  });
});

describe("SaveCopySheet", () => {
  const two = (home: unknown, other: unknown) => ({
    list: [
      { id: "home", name: "Home", url: "http://cz.test", addedAt: 0 },
      { id: "other", name: "Studio", url: "http://studio.test", addedAt: 1 },
    ],
    conns: { home, other },
    isSignedIn: () => true,
  });

  it("exports here, uploads and opens it on the other source", async () => {
    const client = fakeClient({
      "artifact-export": () => ({ file: REF, url: "https://cz.test/dl/x", sender_name: "Me", version: 1, note: "" }),
    });
    const dest = fakeClient({
      upload: () => ({ uploads: [] }),
      "artifact-file-open": () => ({ status: "opened", title: "Plan", version: 1, files: 0, sender: SENDER, artifact_id: "c1" }),
    });
    const fetchMock = jest.fn(async (_url: string, _init?: RequestInit) => ({ ok: true, blob: async () => new Blob(["x"]) }));
    globalThis.fetch = fetchMock as unknown as typeof fetch;
    jest.mocked(uploadFiles).mockImplementation(async (to) => {
      await to.call("upload", { body: { files: [REF] } });
      return [REF];
    });
    const returned = jest.fn();
    const sources = {
      ...two({ client, signedIn: true, source: { id: "home", name: "Home", url: "http://cz.test" } }, { client: dest, signedIn: true }),
      library: { returned },
    };
    const shell = fakeShell({ sources: sources as never });
    await renderInApp(<SaveCopySheet from={{ source: "home", id: "t1", title: "Plan" }} onClose={jest.fn()} />, { client, shell });
    await fireEvent.press(screen.getByTestId("save-copy"));
    await waitFor(() => expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: "other", id: "c1" }));
    expect(returned).toHaveBeenCalledWith("other", "c1");
    expect(fetchMock).toHaveBeenCalledWith("https://cz.test/dl/x", { redirect: "manual", signal: expect.anything() });
    expect(jest.mocked(uploadFiles).mock.calls[0]?.[1]).toEqual([expect.objectContaining({ name: "plan.cadenza" })]);
    expect(dest.call).toHaveBeenCalledWith("upload", { body: { files: [REF] } });
    expect(client.call).not.toHaveBeenCalledWith("upload", expect.anything());
    expect(dest.call).toHaveBeenCalledWith("artifact-file-open", { body: { file: REF, accept: true, source: "http://cz.test" } });
  });

  it("fetches nothing from the server the copy goes to", async () => {
    const client = fakeClient({ "artifact-export": () => ({ file: REF, url: "http://studio.test/api/v1/me", version: 1 }) });
    const fetchMock = jest.fn();
    globalThis.fetch = fetchMock as unknown as typeof fetch;
    const conn = (url: string, c: unknown) => ({ client: c, signedIn: true, source: { url } });
    const sources = two(conn("http://cz.test", client), conn("http://studio.test", fakeClient({})));
    const shell = fakeShell({ sources: sources as never });
    await renderInApp(<SaveCopySheet from={{ source: "home", id: "t1", title: "Plan" }} onClose={jest.fn()} />, { client, shell });
    await fireEvent.press(screen.getByTestId("save-copy"));
    expect(await screen.findByText(/The copy couldn't be downloaded/)).toBeTruthy();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("says so when the copy's download never ends, and sends nothing on", async () => {
    const client = fakeClient({ "artifact-export": () => ({ file: REF, url: "https://cz.test/dl/x", version: 1 }) });
    const dest = fakeClient({});
    globalThis.fetch = (async () => ({ ok: true, blob: () => new Promise(() => undefined) })) as unknown as typeof fetch;
    const sources = two({ client, signedIn: true, source: { id: "home", url: "http://cz.test" } }, { client: dest, signedIn: true });
    const shell = fakeShell({ sources: sources as never });
    await renderInApp(<SaveCopySheet from={{ source: "home", id: "t1", title: "Plan" }} onClose={jest.fn()} />, { client, shell });
    jest.useFakeTimers();
    try {
      await fireEvent.press(screen.getByTestId("save-copy"));
      await act(() => jest.advanceTimersByTimeAsync(10 * 60_000));
      expect(screen.getByText(/The copy couldn't be downloaded/)).toBeTruthy();
    } finally {
      jest.useRealTimers();
    }
    expect(uploadFiles).not.toHaveBeenCalled();
    expect(dest.call).not.toHaveBeenCalled();
  });

  it("offers only the other signed-in sources, told apart by their address", async () => {
    const conn = (id: string, signedIn = true) => ({ client: fakeClient({}), signedIn, source: { id, name: "Cadenza" } });
    const ids = ["192.168.1.5:8080", "192.168.1.5:9090", "192.168.1.5:7070", "192.168.1.5:6060"];
    const list = ids.map((id, i) => ({ id, name: "Cadenza", url: `http://${id}`, addedAt: i }));
    const conns = { [ids[0]!]: conn(ids[0]!), [ids[1]!]: conn(ids[1]!), [ids[2]!]: conn(ids[2]!), [ids[3]!]: conn(ids[3]!, false) };
    const shell = fakeShell({ sources: { list, conns } as never });
    await renderInApp(<SaveCopySheet from={{ source: ids[0]!, id: "t1", title: "Plan" }} onClose={jest.fn()} />, { shell });
    expect(screen.queryByRole("radio", { name: "Cadenza, 192.168.1.5:8080" })).toBeNull();
    expect(screen.getByRole("radio", { name: "Cadenza, 192.168.1.5:9090" })).toBeChecked();
    expect(screen.getByRole("radio", { name: "Cadenza, 192.168.1.5:7070" })).toBeTruthy();
    expect(screen.queryByRole("radio", { name: "Cadenza, 192.168.1.5:6060" })).toBeNull();
  });

  it("keeps the source picked while the artifact around it is drawn again", async () => {
    const conn = (id: string) => ({ client: fakeClient({}), signedIn: true, source: { id, name: id } });
    const ids = ["home", "studio", "attic"];
    const list = ids.map((id, i) => ({ id, name: id, url: `http://${id}.test`, addedAt: i }));
    const shell = fakeShell({ sources: { list, conns: Object.fromEntries(ids.map((id) => [id, conn(id)])) } as never });
    let draw = () => {};
    function Around() {
      const [, again] = useState(0);
      draw = () => again((n) => n + 1);
      return <SaveCopySheet from={{ source: "home", id: "t1", title: "Plan" }} onClose={jest.fn()} />;
    }
    await renderInApp(<Around />, { shell });
    expect(screen.getByRole("radio", { name: "studio" })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: "attic" }));
    await act(async () => draw());
    expect(screen.getByRole("radio", { name: "attic" })).toBeChecked();
  });

  describe("when servers come and go while it is open", () => {
    const opened = () => ({ status: "opened", title: "Plan", version: 1, files: 0, sender: SENDER, artifact_id: "c1" });
    const exports = () => ({ file: REF, url: "http://home.test/dl/x", version: 1 });
    const from = { source: "home", id: "t1", title: "Plan" };

    /** The sheet with these servers signed in to; `now` changes them as another device or Settings would. */
    async function open(...names: string[]) {
      const clients = Object.fromEntries(
        ["home", "studio", "attic", "lab"].map((id) => [id, fakeClient({ "artifact-export": exports, "artifact-file-open": opened })]),
      );
      const live = { in: names, out: [] as string[], names: {} as Record<string, string> };
      const shell = fakeShell();
      const shellNow = () => {
        const list = [...live.in, ...live.out].map((id, i) => ({ id, name: live.names[id] ?? id, url: `http://${id}.test`, addedAt: i }));
        const conns = Object.fromEntries(list.map((s) => [s.id, { client: clients[s.id], signedIn: live.in.includes(s.id), source: s }]));
        const isSignedIn = (id: string) => live.in.includes(id);
        return { ...shell, sources: { ...shell.sources, list, conns, isSignedIn } as never };
      };
      const sheet = (at: typeof from | null) => inApp(<SaveCopySheet from={at} onClose={jest.fn()} />, { shell: shellNow() });
      const view = await renderInApp(<SaveCopySheet from={from} onClose={jest.fn()} />, { shell: shellNow() });
      const now = async (change: Partial<typeof live>, at: typeof from | null = from) => {
        Object.assign(live, change);
        await view.rerender(sheet(at));
      };
      const sentTo = () =>
        Object.keys(clients).filter((id) => clients[id]!.call.mock.calls.some(([name]) => name === "artifact-file-open"));
      return { live, now, sentTo, shell, clients };
    }
    const pick = (name: string) => fireEvent.press(screen.getByRole("radio", { name }));
    const save = () => fireEvent.press(screen.getByTestId("save-copy"));
    const nothingChosen = () => {
      for (const radio of screen.getAllByRole("radio")) expect(radio).not.toBeChecked();
      expect(screen.getByText("Choose a server.")).toBeTruthy();
      expect(screen.getByTestId("save-copy")).toBeDisabled();
    };

    beforeEach(() => {
      jest.mocked(uploadFiles).mockReset().mockResolvedValue([REF]);
      globalThis.fetch = jest.fn(async () => ({ ok: true, blob: async () => new Blob(["x"]) })) as unknown as typeof fetch;
    });

    it("keeps the one chosen when the first goes, and saves there", async () => {
      const s = await open("home", "studio", "attic", "lab");
      await pick("lab");
      await s.now({ in: ["home", "attic", "lab"] });
      expect(screen.getByRole("radio", { name: "lab" })).toBeChecked();
      await save();
      await waitFor(() => expect(s.shell.nav).toHaveBeenCalledWith({ type: "open", source: "lab", id: "c1" }));
      expect(s.sentTo()).toEqual(["lab"]);
    });

    it("keeps the one chosen when servers are added, renamed or in another order", async () => {
      const s = await open("home", "studio", "attic");
      await pick("attic");
      await s.now({ in: ["lab", "attic", "home", "studio"], names: { attic: "Loft" } });
      expect(screen.getByRole("radio", { name: "Loft" })).toBeChecked();
    });

    it("chooses no other when the one chosen is removed", async () => {
      const s = await open("home", "studio", "attic", "lab");
      await pick("lab");
      await s.now({ in: ["home", "studio", "attic"] });
      nothingChosen();
      await pick("attic");
      await save();
      await waitFor(() => expect(s.sentTo()).toEqual(["attic"]));
    });

    it("chooses no other when the one chosen signs out, nor that one when it is signed in to again", async () => {
      const s = await open("home", "studio", "attic", "lab");
      await pick("attic");
      await s.now({ in: ["home", "studio", "lab"], out: ["attic"] });
      nothingChosen();
      await s.now({ in: ["home", "studio", "attic", "lab"], out: [] });
      nothingChosen();
    });

    it("asks also when one other is left, and starts at the first when it is opened anew", async () => {
      const s = await open("home", "studio", "attic");
      await pick("attic");
      await s.now({ in: ["home", "studio"] });
      nothingChosen();
      expect(screen.queryByText(/on studio/)).toBeNull();
      await s.now({}, null);
      await s.now({});
      expect(screen.queryByText("Choose a server.")).toBeNull();
      expect(screen.getByText(/A frozen copy you own on studio/)).toBeTruthy();
      expect(screen.getByTestId("save-copy")).toBeEnabled();
    });

    it("asks nothing of a server that went before the sheet was drawn again", async () => {
      const s = await open("home", "studio", "attic");
      await pick("attic");
      s.live.in = ["home", "studio"];
      await save();
      expect(await screen.findByText("You're no longer signed in to attic, so the copy wasn't saved.")).toBeTruthy();
      expect(uploadFiles).not.toHaveBeenCalled();
      expect(s.sentTo()).toEqual([]);
    });

    it.each(["downloaded", "uploaded"] as const)("ends with a message when its server goes while the copy is %s", async (at) => {
      let goOn = () => {};
      const held = new Promise<void>((done) => (goOn = done));
      if (at === "downloaded") {
        const blob = () => held.then(() => new Blob(["x"]));
        globalThis.fetch = jest.fn(async () => ({ ok: true, blob })) as unknown as typeof fetch;
      } else jest.mocked(uploadFiles).mockImplementation(() => held.then(() => [REF]));
      const s = await open("home", "studio", "attic");
      await pick("attic");
      await save();
      await waitFor(() => expect(at === "downloaded" ? globalThis.fetch : uploadFiles).toHaveBeenCalled());
      await s.now({ in: ["home", "studio"] });
      await act(async () => goOn());
      expect(await screen.findByText("You're no longer signed in to attic, so the copy wasn't saved.")).toBeTruthy();
      expect(uploadFiles).toHaveBeenCalledTimes(at === "downloaded" ? 0 : 1);
      expect(s.sentTo()).toEqual([]);
      nothingChosen();
    });

    it.each([
      ["says the copy may not have been saved", "refuses"],
      ["says it is saved and opens nothing", "answers"],
    ] as const)("%s when its server goes while the copy is added and it %s", async (_says, how) => {
      let goOn = () => {};
      const held = new Promise<void>((done) => (goOn = done));
      const s = await open("home", "studio", "attic");
      s.clients.attic!.call.mockImplementationOnce(async () => {
        await held;
        if (how === "refuses") throw new Error("not signed in");
        return opened();
      });
      await pick("attic");
      await save();
      await waitFor(() => expect(s.sentTo()).toEqual(["attic"]));
      await s.now({ in: ["home", "studio"] });
      await act(async () => goOn());
      if (how === "refuses") {
        expect(await screen.findByText("You're no longer signed in to attic. The copy may not have been saved.")).toBeTruthy();
      } else await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Saved a copy you own"));
      expect(s.shell.nav).not.toHaveBeenCalled();
      expect(s.sentTo()).toEqual(["attic"]);
    });

    it("sends no bytes once its server is gone between the upload's requests", async () => {
      const s = await open("home", "studio", "attic");
      const sent = jest.fn();
      jest.mocked(uploadFiles).mockImplementation(async (_to, _items, opts) => {
        s.live.in = ["home", "studio"];
        opts?.before?.();
        sent();
        return [REF];
      });
      await pick("attic");
      await save();
      expect(await screen.findByText(/no longer signed in to attic/)).toBeTruthy();
      expect(sent).not.toHaveBeenCalled();
      expect(s.sentTo()).toEqual([]);
    });
  });
});
