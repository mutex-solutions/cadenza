// What one server's library shows, and what its store is made of.
import type { ApiError, Client } from "@cadenza/app-transport";
import type { LibraryCounts, LibraryItem } from "@cadenza/app-transport/api";
import type { GroupBy, LibraryFilters } from "./filters.ts";
import type { LibraryKeeper } from "./keptRows.ts";
import type { LibraryView } from "./view.ts";

export interface LibraryState {
  filters: LibraryFilters;
  groupBy: GroupBy;
  /** What the list shows and in which order: rows keep their place until a sort. */
  view: LibraryView;
  /** The rows shown, in the order they keep. */
  items: LibraryItem[];
  /** Starred rows further down than `items` goes; a row can be in both. */
  starred: LibraryItem[];
  /** Counts over the whole library, from the first page. */
  counts?: LibraryCounts;
  /** The filters that `items` and `counts` answer, until a new page arrives. */
  answered: LibraryFilters;
  /** The cursor of the next page; undefined when everything is loaded. */
  next?: string;
  /** True once the first page has arrived. */
  ready: boolean;
  loading: boolean;
  loadingMore: boolean;
  error?: ApiError;
  /** The server is too old for the filters it was last asked for: it shows no rows. */
  older?: boolean;
  /** The new artifact Show went to: its row shows whatever is folded, until you fold something or the order is new. */
  brought?: string;
}

export interface LibraryStoreOptions {
  client: Client;
  kept?: LibraryKeeper;
  /** Rows per page. Default 50. */
  pageSize?: number;
  /** Typing in search and bursts of changes are fetched once after this delay. Default 150 ms. */
  debounceMs?: number;
  /** True when the source will refresh changed rows itself after a server-requested wait. */
  defer?: (reload: () => void) => boolean;
  groupBy?: GroupBy;
  now?: () => number;
}
