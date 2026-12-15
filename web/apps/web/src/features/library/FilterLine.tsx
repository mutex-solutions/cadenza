import { useState } from "react";
import type { LibraryState } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useKeys } from "../../app/keys.tsx";
import { useServices } from "../../app/services.tsx";
import { Icon } from "../../components/Icon.tsx";
import { FilterMenu } from "./FilterMenu.tsx";

/**
 * The one filter line (R91): Needs you · ★ · Filter ▾. It never wraps; the
 * chips show their counts over the whole library, and a chip with nothing
 * behind it stays hidden unless it is on.
 */
export function FilterLine({ state, compact }: { state: LibraryState; compact: boolean }) {
  const { library } = useServices();
  const [open, setOpen] = useState(false);
  const f = state.filters;
  const need = state.counts?.needs_you ?? 0;
  const starred = state.counts?.starred ?? 0;
  useKeys({ filters: () => setOpen(true) });

  return (
    <div className="chips" role="group" aria-label={S.library.filter}>
      {(need > 0 || f.need) && (
        <button
          type="button"
          className="chip need"
          aria-pressed={f.need}
          aria-label={`${S.library.needsYou}, ${need}`}
          onClick={() => library.setFilters((x) => ({ ...x, need: !x.need }))}
        >
          <Icon name="needs" size={14} />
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
          onClick={() => library.setFilters((x) => ({ ...x, star: !x.star }))}
        >
          <Icon name="star" size={14} filled={f.star} />
          <span className="n">{starred}</span>
        </button>
      )}
      <FilterMenu state={state} open={open} onOpenChange={setOpen} compact={compact} />
    </div>
  );
}
