// What the merged library shows, and what its store is made of.
import type { LibraryFilter } from "./sourceFilter.ts";
import type { SourceLibrary } from "./rows.ts";
import type { KeptLibraries, SourceConnection } from "./sourceLibrary.ts";

/** What the library screen shows. */
export interface SourcesLibraryState {
  /** Sources the filter keeps, in connection order. */
  libs: SourceLibrary[];
  /** Every loaded source, whatever the filter: Where's choices, so picking one source still offers the others. */
  allLibs: SourceLibrary[];
  loading: boolean;
  refreshing: boolean;
  /** A source gave the last pull no answer, also when a search or a live change has replaced what the pull asked for. */
  pullMissed?: boolean;
  error: string | null;
  filter: LibraryFilter;
}

export interface SourcesLibraryStoreOptions {
  connections: SourceConnection[];
  now?: () => number;
  pageSize?: number;
  /** Keeps each source's unfiltered library for a start without the server; without it nothing is kept. */
  kept?: KeptLibraries;
}
