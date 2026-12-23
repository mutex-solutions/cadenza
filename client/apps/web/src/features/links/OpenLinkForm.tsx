import { useEffect, useRef, useState, type FormEvent } from "react";
import { linkOpened, typedAddress } from "@cadenza/app-state";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { resolveLink, type LinkResult } from "./resolveLink.ts";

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
  const [pending, setPending] = useState<Extract<LinkResult, { pending: string }>>();
  const decide = useAction(async (decision: "once" | "decline") => {
    if (!pending) return;
    await pending.client.call("shared-decide", { params: { id: pending.pending }, body: { decision } });
    setPending(undefined);
    setSaid({ message: decision === "once" ? "Accepted. It's in your library under Shared with you." : "Declined." });
  });
  const open = useAction(async (raw: string) => {
    setSaid(undefined);
    setPending(undefined);
    const r = await resolveLink(services, raw);
    if ("path" in r) {
      onDone?.();
      navigate(r.path);
    } else if ("href" in r) {
      // A public or shared copy opens outside the app: Recently viewed keeps it.
      const opened = linkOpened(raw, r.title);
      if (opened) recent.opened(opened);
      onDone?.();
      go(r.href);
    } else if ("pending" in r) setPending(r);
    else setSaid(r);
  });
  const started = useRef(false);
  useEffect(() => {
    if (!start || started.current) return;
    started.current = true;
    void open.run(initial);
  }, [start, initial, open]);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!value.trim()) return setSaid({ message: "Paste a Cadenza link first." });
    void open.run(value);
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
          setSaid(undefined);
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
          <div className="btn-row">
            <Button busy={decide.busy} onClick={() => void decide.run("decline")}>
              Decline
            </Button>
            <Button variant="pri" busy={decide.busy} onClick={() => void decide.run("once")}>
              Accept
            </Button>
          </div>
        </div>
      )}
      <ErrorText error={open.error ?? decide.error} />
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
        <Button variant="pri" type="submit" busy={open.busy}>
          Open
        </Button>
      </div>
    </form>
  );
}
