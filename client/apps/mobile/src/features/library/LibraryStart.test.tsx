// What the library says from its first render on, with the real useSources and store: no message that is wrong for a moment.
import { afterEach, expect, it, jest } from "@jest/globals";
import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react-native";
import { ShellContext, type Shell } from "../../app/shell";
import { useSources, type Sources } from "../../app/useSources";
import type { SourceStore } from "../../lib/sourceStore";
import { fakeDisk } from "../../test/disk";
import { SafeArea } from "../../test/safeArea";
import { LibraryScreen } from "./LibraryScreen";

jest.mock("../../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: async () => null, setItemAsync: async () => undefined, deleteItemAsync: async () => undefined },
}));

/** Every message and count rendered, in order, each once in a row. */
const mockShown: string[] = [];
jest.mock("./EmptyState", () => {
  const real = jest.requireActual<typeof import("./EmptyState")>("./EmptyState");
  return {
    EmptyState: (p: { title: string }) => {
      if (mockShown.at(-1) !== p.title) mockShown.push(p.title);
      return real.EmptyState(p);
    },
  };
});
jest.mock("./LibraryHeader", () => ({
  LibraryHeader: (p: { total?: number }) => {
    if (p.total !== undefined) mockShown.push(`Library ${p.total}`);
    return null;
  },
}));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };

afterEach(() => {
  jest.restoreAllMocks();
});

it("signed out, never says the library is empty, at start or when the server's mode arrives", async () => {
  let answer: () => void = () => undefined;
  const version = new Promise<Response>((done) => {
    answer = () =>
      done(
        new Response(JSON.stringify({ mode: "public", server: "0.3.2", legal: {} }), { headers: { "content-type": "application/json" } }),
      );
  });
  jest.spyOn(globalThis, "fetch").mockImplementation(() => version);
  const store = { load: async () => ({ sources: [HOME], tokens: {} }), getDevice: async () => null } as unknown as SourceStore;
  const disk = fakeDisk();
  const diskOf = () => disk;
  let sources: Sources | undefined;
  function App(props: { children: ReactNode }) {
    sources = useSources(store, diskOf);
    // As App.tsx does: nothing of the library before the saved sources are read.
    if (!sources.list) return null;
    return (
      <SafeArea>
        <ShellContext.Provider value={{ sources, toast: () => undefined } as unknown as Shell}>{props.children}</ShellContext.Provider>
      </SafeArea>
    );
  }
  const menu = { copyLink: () => undefined, access: () => undefined };
  await render(
    <App>
      <LibraryScreen onOpen={() => undefined} onOpenLink={() => undefined} onSignIn={() => undefined} menu={menu} />
    </App>,
  );
  expect(await screen.findByText("You're signed out of Home.")).toBeTruthy();
  answer();
  await waitFor(() => expect(sources?.modes).toEqual({ [HOME.id]: "Public" }));
  expect(await screen.findByText("You're signed out of Home.")).toBeTruthy();
  expect(new Set(mockShown)).toEqual(new Set(["Loading your library…", "You're signed out of Home."]));
  expect(mockShown.at(-1)).toBe("You're signed out of Home.");
});
