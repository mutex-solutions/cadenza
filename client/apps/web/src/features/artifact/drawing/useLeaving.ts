// What a drawing does when its page is left, hidden or closed, and when the connection comes or goes: the strokes are kept.
import { useEffect, useRef, type RefObject } from "react";
import { mayTry } from "@cadenza/app-state/web";
import { composing } from "@cadenza/ui-web";
import { beforeLeaving } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { askBeforeLeaving } from "../editor/unsavedDrafts.ts";
import type { Session } from "./session.ts";

/** Whether the editor is gone. Ctrl+S saves here too, before the browser takes it. */
export function useLeaving(s: Session, notify: () => void): RefObject<boolean> {
  const app = useServices();
  const gone = useRef(false);
  useEffect(() => {
    const leave = () => {
      s.stop();
      if (!s.resume && !s.start.insert) void s.save(true);
    };
    const off = beforeLeaving(leave);
    const key = (e: KeyboardEvent) => {
      if (!composing(e) && (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        e.stopImmediatePropagation();
        void s.save(true);
      }
    };
    const online = () => {
      s.offline = !mayTry(navigator.onLine, false, app.client.baseUrl, location.href);
      notify();
    };
    const warn = (e: BeforeUnloadEvent) => {
      if (s.dirty) {
        s.keep();
        askBeforeLeaving(e);
      }
    };
    gone.current = s.left = false;
    window.addEventListener("keydown", key, true);
    const keep = () => s.keep();
    window.addEventListener("blur", keep);
    window.addEventListener("popstate", leave, true);
    window.addEventListener("online", online);
    window.addEventListener("offline", online);
    window.addEventListener("beforeunload", warn);
    window.addEventListener("pagehide", leave);
    return () => {
      off();
      s.stop();
      // Only once the last stroke is kept.
      gone.current = s.left = true;
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("blur", keep);
      window.removeEventListener("popstate", leave, true);
      window.removeEventListener("online", online);
      window.removeEventListener("offline", online);
      window.removeEventListener("beforeunload", warn);
      window.removeEventListener("pagehide", leave);
    };
  }, [s, app.client.baseUrl, notify]);
  return gone;
}
