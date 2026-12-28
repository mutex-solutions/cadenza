/** The library screen on the real store and a server in memory, for the tests of its five rows and held order. */
import { jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { SourcesLibraryStore, type Grouping, type RecentStore } from "@cadenza/app-state";
import { fakeLibrary } from "@cadenza/app-state/test/library";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { LibraryScreen, type LibraryScreenProps } from "../features/library/LibraryScreen";
import { libItem, shellWith } from "./library";

export const NOW = new Date(2026, 11, 25, 12).getTime();
export const HOUR = 3_600_000;
const HOME = { id: "home", name: "Home", url: "http://cz.local", addedAt: 0 };

/** n artifacts of one session, the newest first: s1-1 is an hour old, s1-2 two hours. */
export function session(id: string, n: number, extra: Partial<LibraryItem> = {}, age = 0): LibraryItem[] {
  return Array.from({ length: n }, (_, i) =>
    libItem(`${id}-${i + 1}`, { session_id: id, updated_at: NOW - (age + i + 1) * HOUR, ...extra }),
  );
}

export const asks = { open_questions: 1, needs_you: true };
export const answered = { open_questions: 0, needs_you: false };

export async function calmLibrary(
  rows: LibraryItem[],
  o: { by?: Grouping | "kept"; old?: boolean; pageSize?: number; recent?: RecentStore; props?: Partial<LibraryScreenProps> } = {},
) {
  const server = fakeLibrary(rows, { countsSessions: !o.old });
  const store = new SourcesLibraryStore({
    connections: [{ source: HOME, client: server.client }],
    pageSize: o.pageSize ?? 200,
    now: () => Date.now(),
  });
  // By client unless a test says otherwise; "kept" leaves it to what this phone kept.
  if (o.by !== "kept") store.setGroupBy(o.by ?? "client");
  const { Wrapper, toast } = shellWith(store as never, [HOME], { home: { client: server.client } }, o.recent);
  const props = {
    onOpen: jest.fn(),
    onOpenLink: jest.fn(),
    onSignIn: jest.fn(),
    menu: { copyLink: jest.fn(), access: jest.fn() },
    ...o.props,
  };
  const ui = <LibraryScreen {...props} />;
  const view = await render(ui, { wrapper: Wrapper });
  await act(async () => void (await store.refresh()));
  return { server, store, toast, props, view, Wrapper, ui };
}

/** The artifacts on screen, top to bottom. */
export const shown = () => screen.queryAllByTestId(/^row-[^-]+-\d+$/).map((r) => String(r.props.testID).slice(4));
export const quiet = (store: SourcesLibraryStore) => act(async () => void (await store.reload()));
