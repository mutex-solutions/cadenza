import { Suspense } from "react";
import { lazy } from "../../app/lazy.ts";
import { menuFilterCount } from "@cadenza/app-state";
import { type LibraryState } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { Icon, Menu } from "@cadenza/ui-web";

// The menu's choices load when it first opens (bundle budget).
const FilterMenuBody = lazy(() => import("./FilterMenuBody.tsx"));

export interface FilterMenuProps {
  state: LibraryState;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The sidebar shows the icon only. */
  compact: boolean;
}

/** Filter ▾: Who, Where and Also. Choices apply at once and the menu stays open. */
export function FilterMenu({ state, open, onOpenChange, compact }: FilterMenuProps) {
  const f = state.filters;
  const n = menuFilterCount(f);
  return (
    <Menu
      label={n ? `${S.library.filter}, ${n} set` : S.library.filter}
      title={`${S.library.filter} · f`}
      buttonClass={`chip fbtn${n ? " on" : ""}`}
      open={open}
      onOpenChange={onOpenChange}
      button={
        <>
          <Icon name="funnel" size={14} />
          {!compact && <span>{S.library.filter}</span>}
          {n > 0 && <span className="n">{n}</span>}
          {!compact && <Icon name="down" size={12} />}
        </>
      }
    >
      {() => (
        <Suspense fallback={null}>
          <FilterMenuBody state={state} />
        </Suspense>
      )}
    </Menu>
  );
}
