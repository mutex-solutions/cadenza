import { useState } from "react";
import type { LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { StartIcon } from "@cadenza/ui-web";
import { useKeys } from "../../app/keys.tsx";
import { useServices } from "../../app/services.tsx";
import { useAllCounts } from "./allCounts.ts";
import { FilterMenu } from "./lazy.tsx";
import { useRecent } from "./useRecent.ts";

/**
 * The filter line: Needs you · ★ · Recent · Filter ▾. Chips count over the whole library, every source shown;
 * a chip with nothing behind it stays hidden unless it is on. Recent shows Recently viewed in place of
 * the library; any other chip goes back to the library.
 */
export function FilterLine({ state, compact }: { state: LibraryState; compact: boolean }) {
  const { library, recent } = useServices();
  const opened = useRecent();
  const [open, setOpen] = useState(false);
  const f = state.filters;
  const counts = useAllCounts(state);
  const need = counts?.needs_you ?? 0;
  const starred = counts?.starred ?? 0;
  useKeys({ filters: () => setOpen(true) });

  return (
    <div className="chips" role="group" aria-label={S.library.filter}>
      {(need > 0 || f.need) && (
        <button
          type="button"
          className="chip need"
          aria-pressed={f.need}
          aria-label={`${S.library.needsYou}, ${need}`}
          onClick={() => {
            recent.show(false);
            library.setFilters((x) => ({ ...x, need: !x.need }));
          }}
        >
          <StartIcon name="needs" size={14} />
          {!compact && <span>{S.library.needsYou}</span>}
          <span className="n">{need}</span>
        </button>
      )}
      {(starred > 0 || f.star) && (
        <button
          type="button"
          className="chip"
          aria-pressed={f.star}
          aria-label={`${S.library.starred}, ${starred}`}
          onClick={() => {
            recent.show(false);
            library.setFilters((x) => ({ ...x, star: !x.star }));
          }}
        >
          <StartIcon name="star" size={14} filled={f.star} />
          <span className="n">{starred}</span>
        </button>
      )}
      {(opened.entries.length > 0 || opened.showing) && (
        <button
          type="button"
          className="chip recent-chip"
          aria-pressed={opened.showing}
          aria-label={`${S.library.recent}, ${opened.entries.length}`}
          onClick={() => recent.show(!opened.showing)}
        >
          <StartIcon name="clock" size={14} />
          {!compact && <span className="chip-l">{S.library.recentChip}</span>}
          <span className="n">{opened.entries.length}</span>
        </button>
      )}
      <FilterMenu state={state} open={open} onOpenChange={setOpen} compact={compact} />
    </div>
  );
}
