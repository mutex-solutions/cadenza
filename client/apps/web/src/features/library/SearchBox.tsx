import { useEffect, useRef } from "react";
import { clipSearch } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { composing, StartIcon } from "@cadenza/ui-web";
import { useKeys } from "../../app/keys.tsx";
import { useServices } from "../../app/services.tsx";

/** The library search: filters as you type, on the server. Esc clears it, then leaves it. */
export function SearchBox({ q, loading }: { q: string; loading: boolean }) {
  const { library } = useServices();
  const input = useRef<HTMLInputElement>(null);
  const pending = useRef(false);
  const set = (v: string) => {
    pending.current = false;
    library.setFilters((f) => ({ ...f, q: v }));
  };
  const focusFirst = () => input.current?.closest(".lib-main, .sidebar")?.querySelector<HTMLElement>("[data-row]")?.focus();
  useEffect(() => {
    if (loading || !pending.current) return;
    pending.current = false;
    focusFirst();
  }, [loading]);

  useKeys({
    search: () => {
      input.current?.focus();
      input.current?.select();
    },
    back: (e) => {
      if (e.target !== input.current) return false;
      if (q) set("");
      else input.current?.blur();
    },
  });

  return (
    <label className="search-in">
      <StartIcon name="search" />
      <input
        ref={input}
        type="search"
        value={q}
        placeholder={S.library.searchHint}
        aria-label={S.library.search}
        autoComplete="off"
        spellCheck={false}
        enterKeyHint="go"
        onKeyDown={(e) => {
          if (e.key !== "ArrowDown" || composing(e.nativeEvent)) return;
          e.preventDefault();
          if (loading) pending.current = true;
          else focusFirst();
        }}
        onBlur={() => {
          pending.current = false;
        }}
        onChange={(e) => set(clipSearch(e.target.value))}
      />
      {q ? (
        <button type="button" className="qx" aria-label={S.library.clearSearch} onClick={() => (set(""), input.current?.focus())}>
          <StartIcon name="close" size={14} />
        </button>
      ) : (
        <kbd className="kh" aria-hidden="true">
          /
        </kbd>
      )}
    </label>
  );
}
