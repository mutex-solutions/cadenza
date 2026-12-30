import { createContext, useContext, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { KeyId } from "@cadenza/keys";
import { composing } from "@cadenza/ui-web";
import type { Kept } from "./fieldKeys.ts";
import type { KeyHandlers } from "./keyHandlers.ts";
import { singleKeysPref } from "./prefs.ts";
import { freshKey, modalOpen, typingIn } from "./keyTarget.ts";
import { movesMade } from "./router.tsx";
import { byItself, untilLoaded } from "./staleChunks.ts";

type Late = typeof import("./lateKeys.ts");
let late: Late | undefined;
const waiting = new Set<(keys: Late) => void>();

/** Starts a list's focus listener with its keys, unless that list has already gone. */
export function whenKeys(start: (keys: Late) => () => void): () => void {
  if (late) return start(late);
  let stop: (() => void) | undefined;
  const begin = (keys: Late) => {
    stop = start(keys);
  };
  waiting.add(begin);
  return () => {
    waiting.delete(begin);
    stop?.();
  };
}

/**
 * Loads the key list and what runs with it. They come right after the first screen: showing it needs neither.
 *
 * @internal Exported for the tests.
 */
export function loadKeys(): Promise<void> {
  return import("./lateKeys.ts").then((m) => {
    late = m;
    waiting.forEach((start) => start(m));
    waiting.clear();
  });
}

/** @internal For its tests: as before the key list has loaded. */
export function forgetKeys(): void {
  late = undefined;
}

export type { KeyHandlers };

/** Runs actions by name, for the command bar. */
export interface KeyRunner {
  /** Runs an action as its key would; false when nothing on screen takes it. */
  run(id: KeyId): boolean;
  /** True when something on screen handles the action. */
  has(id: KeyId): boolean;
}

interface Registry extends KeyRunner {
  add(h: { readonly current: KeyHandlers }, base: boolean): () => void;
  /** Keeps the keys of these actions that nothing takes, until the function it returns is called: then they run. */
  hold(ids: readonly KeyId[]): () => void;
}

const Ctx = createContext<Registry | null>(null);

const keep = (e: KeyboardEvent, ids: readonly KeyId[] = []): Kept => ({ e, move: movesMade(), ids });

/** The browser's own search has this key too: it must not open while the app's can't yet. */
const isSearchKey = (e: KeyboardEvent) => (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === "k";

function opensField(e: KeyboardEvent): boolean {
  if (e.altKey || e.isComposing || typingIn(e.target)) return false;
  if (e.ctrlKey || e.metaKey) return isSearchKey(e) || (!e.shiftKey && e.key === ";");
  return singleKeysPref.get() && [":", "/", "c", "r"].includes(e.key);
}

function makeRegistry(): Registry & { press(ids: readonly KeyId[], e: KeyboardEvent): boolean } {
  // Newest first; the app's own keys (base) come after every screen's.
  let stack: { h: { readonly current: KeyHandlers }; base: boolean }[] = [];
  const dispatch = (ids: readonly KeyId[], e: KeyboardEvent): boolean => {
    for (const id of ids) {
      for (const { h } of stack) {
        const run = h.current[id];
        if (run && run(e) !== false) return true;
      }
    }
    return false;
  };
  const awaited = new Set<{ ids: readonly KeyId[]; kept: Kept[] }>();
  return {
    hold(ids) {
      const wait = { ids, kept: [] as Kept[] };
      awaited.add(wait);
      return () => {
        awaited.delete(wait);
        // Once the screen that has its answer is on the page, with its handlers.
        queueMicrotask(() => late?.runKept(wait.kept, (key) => dispatch(key.ids, key.e)));
      };
    },
    add(h, base) {
      const entry = { h, base };
      stack = base ? [...stack, entry] : [entry, ...stack];
      return () => {
        stack = stack.filter((x) => x !== entry);
      };
    },
    press(ids, e) {
      if (dispatch(ids, e)) return true;
      const wait = [...awaited].find((w) => ids.some((id) => w.ids.includes(id)));
      if (wait) {
        const key = keep(e, ids);
        wait.kept.push(key);
        late?.awaitField(key);
      }
      return !!wait;
    },
    run: (id) => dispatch([id], new KeyboardEvent("keydown")),
    has: (id) => stack.some(({ h }) => !!h.current[id]),
  };
}

/**
 * One keydown listener for the whole app; the newest registration wins, so the screen in front gets the key first
 * and the app's own keys (go to, scroll, back) take what no screen wanted. Until the app is `ready` it only keeps the keys.
 */
export function KeyProvider({ ready = true, children }: { ready?: boolean; children: ReactNode }) {
  const [registry] = useState(makeRegistry);
  // Keys pressed before the key list has loaded run as soon as it has.
  const early = useRef<Kept[]>([]);

  // Layout effect, as for the handlers: a key pressed the moment the screen is on the page counts.
  useLayoutEffect(() => {
    let matcher = ready ? late?.createKeys(registry.press) : undefined;
    let loading = false;
    const part = byItself(true);
    const request = new AbortController();
    const load = () => {
      loading = true;
      const loaded = () => {
        matcher = late?.createKeys(registry.press);
        late?.runKept(early.current.splice(0), ({ e }) => matcher?.take(e, true));
      };
      // When it could not load, the next key asks again.
      const done = () => {
        if (request.signal.aborted) return;
        early.current = [];
        loading = false;
      };
      void untilLoaded(loadKeys, part, request.signal).then(() => {
        loaded();
        done();
      }, done);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return matcher?.reset();
      if (matcher) return matcher.take(e);
      const typing = typingIn(e.target);
      // What is typed into a field, a password too, is never kept here.
      // AltGr types a letter and says ctrl and alt, on Windows.
      if (typing && (e.altKey || (!e.ctrlKey && !e.metaKey && e.key !== "Escape"))) return;
      if (!modalOpen()) {
        // A focused button or link would otherwise act before the matcher can see the opener.
        if ((e.key === "Enter" || e.key === " ") && !typing) {
          const last = early.current.findLast(({ e }) => (e.key === "Escape" && !composing(e)) || opensField(e));
          if (last && last.e.key !== "Escape" && freshKey(last.e, last.move)) e.preventDefault();
        }
        if (e.key === "Escape" && !composing(e)) {
          const search = early.current.findIndex((key) => isSearchKey(key.e) && freshKey(key.e, key.move));
          if (search >= 0) {
            early.current.splice(search);
            return;
          }
        }
        early.current.push(keep(e));
      }
      if (isSearchKey(e)) e.preventDefault();
      if (!ready) return;
      if (!typing) part.ask();
      if (!loading) load();
    };
    if (!matcher) {
      const clear = () => {
        early.current = [];
      };
      const options = { signal: request.signal };
      document.addEventListener("pointerdown", clear, options);
      document.addEventListener(
        "focusin",
        (e) => {
          if (typingIn(e.target)) clear();
        },
        options,
      );
    }
    if (early.current.length) part.ask();
    if (ready && (!matcher || early.current.length)) load();
    document.addEventListener("keydown", onKey);
    return () => {
      late?.cancelField();
      request.abort();
      document.removeEventListener("keydown", onKey);
    };
  }, [registry, ready]);

  return <Ctx.Provider value={registry}>{children}</Ctx.Provider>;
}

/** Handles keys from the key list while the component is shown. `base` handlers run after every screen's. */
export function useKeys(handlers: KeyHandlers, base = false): void {
  const reg = useContext(Ctx);
  const ref = useRef(handlers);
  ref.current = handlers;
  // Layout effect: the handler is ready as soon as the screen is on the page.
  useLayoutEffect(() => reg?.add(ref, base), [reg, base]);
}

/**
 * While a screen doesn't know yet whether it takes these keys, pass their actions: one pressed now runs when `ids` is
 * undefined again. Pass the same list each time.
 */
export function useAwaitedKeys(ids: readonly KeyId[] | undefined): void {
  const reg = useContext(Ctx);
  useLayoutEffect(() => (ids ? reg?.hold(ids) : undefined), [reg, ids]);
}

const NONE: KeyHandlers = {};

/**
 * Handles keys with what loads after the first screen: `make` gives the handlers when a key comes, and until that
 * has loaded there are none.
 */
export function useLateKeys(make: (late: Late) => KeyHandlers, base = false): void {
  const reg = useContext(Ctx);
  const ref = useRef(make);
  ref.current = make;
  useLayoutEffect(() => {
    const h = {
      get current() {
        return late ? ref.current(late) : NONE;
      },
    };
    return reg?.add(h, base);
  }, [reg, base]);
}

const NO_KEYS: KeyRunner = { run: () => false, has: () => false };

/** Runs actions by name where the keys work. */
export function useKeyRunner(): KeyRunner {
  return useContext(Ctx) ?? NO_KEYS;
}
