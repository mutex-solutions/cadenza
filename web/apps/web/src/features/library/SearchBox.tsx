import { useRef } from "react";
import { S } from "@cadenza/strings";
import { useKeys } from "../../app/keys.tsx";
import { useServices } from "../../app/services.tsx";
import { Icon } from "../../components/Icon.tsx";

/**
 * The one search box (plan 5.1): filters as you type, on the server, over
 * titles, block names, agents, machines and repos. `/` or ctrl K puts you
 * here; esc clears it, then leaves it.
 */
export function SearchBox({ q }: { q: string }) {
  const { library } = useServices();
  const input = useRef<HTMLInputElement>(null);
  const set = (v: string) => library.setFilters((f) => ({ ...f, q: v }));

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
      <Icon name="search" />
      <input
        ref={input}
        type="search"
        value={q}
        placeholder={S.library.search}
        aria-label={S.library.search}
        autoComplete="off"
        spellCheck={false}
        enterKeyHint="go"
        onChange={(e) => set(e.target.value)}
      />
      {q ? (
        <button type="button" className="qx" aria-label={S.library.clearSearch} onClick={() => (set(""), input.current?.focus())}>
          <Icon name="close" size={14} />
        </button>
      ) : (
        <kbd className="kh" aria-hidden="true">
          /
        </kbd>
      )}
    </label>
  );
}
