import { useEffect, useRef, useState, type FormEvent } from "react";
import { linkOpened, NameLine } from "@cadenza/app-state";
import { typedAddress } from "@cadenza/app-state/web";
import { Button, ErrorText, TextField } from "@cadenza/ui-web";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { SeenAs } from "../names/SeenAs.tsx";
import { resolveLink, type LinkResult } from "./resolveLink.ts";

/** Something that waits for your answer, with the @name an accept shows to the others there. */
type Pending = Extract<LinkResult, { pending: string }> & { line: NameLine };

export interface OpenLinkFormProps {
  initial?: string;
  /** Open `initial` at once, without pressing Open. */
  start?: boolean;
  /** Leaves for a copy's page; tests pass a fake. */
  go?: (href: string) => void;
  /** Called when the link opened, or Add a source took over. */
  onDone?: () => void;
}

/**
 * The link to open, for the dialog and the /open page: the server says what it is. The app never reads the clipboard
 * on its own; the link comes only from what you paste or type (or ?url=).
 */
export function OpenLinkForm({ initial = "", start, go = (href) => location.assign(href), onDone }: OpenLinkFormProps) {
  const services = useServices();
  const { recent, sources } = services;
  const [value, setValue] = useState(initial);
  const [said, setSaid] = useState<{ message: string; otherHost?: string }>();
  const [pending, setPending] = useState<Pending>();
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const started = useRef(false);
  // Counts what makes an answer on its way too late: another link, an edit, or leaving.
  const latest = useRef(0);
  const forget = () => {
    setSaid(undefined);
    setPending(undefined);
    setError(null);
    setBusy(false);
    return ++latest.current;
  };
  /** Runs f, and gives its answer or error to this form only while nothing newer took its place. */
  const ask = async <T,>(mine: number, f: () => Promise<T>, then: (out: T) => void) => {
    setBusy(true);
    try {
      const out = await f();
      if (mine === latest.current) then(out);
    } catch (e) {
      if (mine === latest.current) setError(e);
    } finally {
      if (mine === latest.current) setBusy(false);
    }
  };
  const decide = (p: Pending, decision: "once" | "decline") => {
    setError(null);
    const answer = (as = {}) => p.client.call("shared-decide", { params: { id: p.pending }, body: { decision, ...as } });
    void ask<unknown>(
      ++latest.current,
      () => (decision === "once" ? p.line.go(answer) : answer()),
      (went) => {
        if (!went) return;
        setPending(undefined);
        setSaid({ message: decision === "once" ? "Accepted. It's in your library under Shared with you." : "Declined." });
      },
    );
  };
  const open = (raw: string) => {
    void ask(
      forget(),
      () => resolveLink(services, raw),
      (r) => {
        if ("path" in r) {
          onDone?.();
          navigate(r.path);
        } else if ("href" in r) {
          // A public or shared copy opens outside the app: Recently viewed keeps it.
          const opened = linkOpened(raw, r.title);
          if (opened) recent.opened(opened);
          onDone?.();
          go(r.href);
        } else if ("pending" in r) setPending({ ...r, line: new NameLine(r.client) });
        else setSaid(r);
      },
    );
  };
  useEffect(() => {
    if (!start || started.current) return;
    started.current = true;
    open(initial);
  });
  useEffect(
    () => () => {
      latest.current++;
      started.current = false;
    },
    [],
  );
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!value.trim()) return setSaid({ message: "Paste a Cadenza link first." });
    open(value);
  };
  const addable = said?.otherHost && sources.getState().enabled ? said.otherHost : undefined;
  return (
    <form className="form" onSubmit={submit} noValidate>
      <TextField
        id="open-link"
        label="Link"
        value={value}
        onChange={(e) => {
          setValue(e.target.value);
          forget();
        }}
        placeholder="https://cadenza.example.com/a/…"
        autoComplete="off"
        autoCapitalize="off"
        spellCheck={false}
        inputMode="url"
        // eslint-disable-next-line jsx-a11y/no-autofocus -- it exists to take one pasted link
        autoFocus
      />
      {said && (
        <p className="error" role="alert">
          {addable ? `${addable} isn't one of your sources.` : said.message}
        </p>
      )}
      {pending && (
        <div className="cz-ask" role="alert">
          <p>Someone shared {pending.title ? <b>“{pending.title}”</b> : "this"} with you. It opens once you accept.</p>
          <SeenAs line={pending.line} kind="accept" />
          <div className="btn-row">
            <Button busy={busy} onClick={() => decide(pending, "decline")}>
              Decline
            </Button>
            <Button variant="pri" busy={busy} onClick={() => decide(pending, "once")}>
              Accept
            </Button>
          </div>
        </div>
      )}
      <ErrorText error={error} />
      <div className="btn-row">
        {addable && (
          <Button
            onClick={() => {
              onDone?.();
              sources.setAdding(true, typedAddress(value)?.server ?? addable);
            }}
          >
            Add it as a source
          </Button>
        )}
        <Button variant="pri" type="submit" busy={busy && !pending}>
          Open
        </Button>
      </div>
    </form>
  );
}
