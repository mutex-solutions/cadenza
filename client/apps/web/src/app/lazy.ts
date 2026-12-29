// A screen owns its wait for code. A suspended React.lazy child never mounts, so it cannot clean up a probe on leaving.
import {
  createContext,
  createElement,
  Suspense,
  useContext,
  useSyncExternalStore,
  type ComponentProps,
  type ComponentType,
  type ReactNode,
} from "react";
import { loadAhead } from "./firstScreen.ts";
import { needsReload, untilLoaded, type Part } from "./staleChunks.ts";

const Fallback = createContext<ReactNode>(null);

/** The same placeholder for a file that is loading and for children that suspend. */
export function LoadingBoundary({ fallback, children }: ComponentProps<typeof Suspense>) {
  return createElement(Suspense, { fallback }, createElement(Fallback, { value: fallback }, children));
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- any props, as React.lazy has it
type Any = ComponentType<any>;

/** One load for every mounted copy, and only the result is kept after the last one leaves. */
export function lazy<T extends Any>(load: () => Promise<{ default: T }>, part?: Part) {
  let ready: T | undefined;
  let pending: AbortController | undefined;
  const listeners = new Set<() => void>();
  const current = () => ready;
  function subscribe(notify: () => void) {
    if (ready) return () => {};
    listeners.add(notify);
    if (!pending) {
      const request = new AbortController();
      pending = request;
      void untilLoaded(part ? load : () => loadAhead(load), part, request.signal).then(
        ({ default: component }) => {
          if (request.signal.aborted) return;
          ready = component;
          for (const tell of listeners) tell();
        },
        async (e: unknown) => {
          if (request.signal.aborted) return;
          console.error(e);
          await part?.asked;
          if (!request.signal.aborted) void needsReload();
        },
      );
    }
    return () => {
      listeners.delete(notify);
      if (listeners.size) return;
      pending?.abort();
      pending = undefined;
    };
  }
  function Later(props: ComponentProps<T>) {
    const Component = useSyncExternalStore(subscribe, current);
    const fallback = useContext(Fallback);
    return Component ? createElement(Fallback, { value: null }, createElement(Component, props)) : fallback;
  }
  return Object.assign(Later, { preload: () => subscribe(() => {}) });
}
