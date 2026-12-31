// Leaving a page with words that only the page itself still has: this browser has no room for them, and the server isn't
// there. The page stays open and says so; where nothing would be lost, nobody is asked.
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { S } from "@cadenza/strings";
import { Button, Dialog } from "@cadenza/ui-web";
import { copyKeysHint, copyText, selectText } from "./clipboard.ts";
import { askLeaving } from "./router.tsx";
import "./askLeaving.css";

const say = S.leaving;
/** A server that answers this soon has the words before anybody has to be asked. */
const SOON_MS = 500;

interface Words {
  /** Whether leaving now loses something. It tries to keep it here first. */
  loses: () => boolean;
  /** So much longer nobody is asked, because something has to come first. */
  waits?: () => number;
  /** Sends or keeps it once more. */
  again: () => unknown;
  /** What it says, one of S.leaving. */
  why: string;
  /** The words, to copy. */
  text?: () => string;
  /** What can't be copied as text goes into a file instead. */
  download?: () => void;
}

/** May the page go? Nothing when it may at once, else once the words are safe or the person said so. */
type Ask = () => Promise<boolean> | undefined;

/** Holds the page while its words would be lost, however it is left. ask is for ways out that change no address. */
export function useAskLeaving(words: Words): { ask: Ask; question: ReactNode } {
  const now = useRef(words);
  now.current = words;
  const [shown, show] = useState(false);
  const end = useRef<(leave: boolean) => void>(undefined);
  const ask = useCallback<Ask>(() => {
    if (!now.current.loses()) return undefined;
    // Another way out was tried meanwhile: the last one is the one asked about.
    end.current?.(false);
    return new Promise((answer) => {
      const timer = setTimeout(() => show(true), SOON_MS + (now.current.waits?.() ?? 0));
      const mine = (leave: boolean) => {
        if (end.current !== mine) return;
        end.current = undefined;
        clearTimeout(timer);
        show(false);
        answer(leave);
      };
      end.current = mine;
      void Promise.resolve(now.current.again())
        .catch(() => undefined)
        .then(() => {
          if (end.current !== mine) return;
          if (now.current.loses()) show(true);
          else mine(true);
        });
    });
  }, []);
  useEffect(() => {
    const stop = askLeaving(ask);
    const unload = (e: BeforeUnloadEvent) => {
      if (now.current.loses()) e.preventDefault();
    };
    window.addEventListener("beforeunload", unload);
    return () => {
      stop();
      window.removeEventListener("beforeunload", unload);
      end.current?.(false);
    };
  }, [ask]);
  const question = shown && <Question words={words} end={(leave) => end.current?.(leave)} />;
  return { ask, question };
}

function Question({ words, end }: { words: Words; end: (leave: boolean) => void }) {
  const [said, tell] = useState("");
  const [byHand, setByHand] = useState<string>();
  const [busy, setBusy] = useState(false);
  const area = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    if (byHand !== undefined && area.current) selectText(area.current);
  }, [byHand]);
  const copy = async () => {
    const text = words.text?.() ?? "";
    const ok = await copyText(text);
    tell(ok ? S.toast.copied : copyKeysHint());
    setByHand(ok ? undefined : text);
  };
  const again = async () => {
    setBusy(true);
    tell("");
    await Promise.resolve(words.again()).catch(() => undefined);
    setBusy(false);
    if (words.loses()) tell(say.still);
    else end(true);
  };
  return (
    <Dialog title={say.title} onClose={() => end(false)} className="leave-dlg">
      <p className="dlg-hint">{words.why}</p>
      {byHand !== undefined && <textarea ref={area} className="in" readOnly rows={5} aria-label={say.copy} value={byHand} />}
      <p className="dlg-hint" role="status">
        {said}
      </p>
      <div className="dlg-actions stack">
        <Button variant="link-danger" onClick={() => end(true)}>
          {say.leave}
        </Button>
        <Button busy={busy} onClick={() => void again()}>
          {say.again}
        </Button>
        {words.download ? (
          <Button variant="pri" onClick={words.download}>
            {say.download}
          </Button>
        ) : (
          <Button variant="pri" onClick={() => void copy()}>
            {say.copy}
          </Button>
        )}
      </div>
    </Dialog>
  );
}
