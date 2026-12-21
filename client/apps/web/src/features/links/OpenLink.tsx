import { useState, type FormEvent } from "react";
import { NOT_A_LINK, linkOpened, linkOutcome, parseLink } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { Button, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { artifactPath, navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";

/** Where a link leads: an artifact path in this app, another page, or why it can't open. */
export type LinkResult = { path: string } | { href: string; title?: string } | { message: string } | { pending: string; title?: string };

/**
 * Asks the server what a pasted link points at.
 * @internal Exported for its tests.
 */
export async function resolveLink(client: Client, raw: string): Promise<LinkResult> {
  const link = parseLink(raw);
  if (!link) return { message: NOT_A_LINK };
  const res = await client.call("link-resolve", { query: { url: link.url } });
  const out = linkOutcome(res);
  if ("open" in out) return { path: artifactPath(out.open) };
  if ("visit" in out) return res.title ? { href: out.visit, title: res.title } : { href: out.visit };
  if ("pending" in out) return out;
  return { message: out.message };
}

/**
 * + → Open a link: paste a Cadenza link and the server says what it is. The app never reads the clipboard on its
 * own; the link comes only from what you paste or type (or ?url=).
 */
export default function OpenLinkPage({
  initial = "",
  go = (href: string) => location.assign(href),
}: {
  initial?: string;
  go?: (href: string) => void;
}) {
  const { client, recent } = useServices();
  const [value, setValue] = useState(initial);
  const [message, setMessage] = useState("");
  const [pending, setPending] = useState<{ id: string; title?: string } | null>(null);
  const decide = useAction(async (decision: "once" | "decline") => {
    if (!pending) return;
    await client.call("shared-decide", { params: { id: pending.id }, body: { decision } });
    setPending(null);
    setMessage(decision === "once" ? "Accepted. It's in your library under Shared with you." : "Declined.");
  });
  const open = useAction(async (raw: string) => {
    setMessage("");
    const r = await resolveLink(client, raw);
    if ("path" in r) navigate(r.path);
    else if ("href" in r) {
      // A public or shared copy opens outside the app: Recently viewed keeps it.
      const opened = linkOpened(raw, r.title);
      if (opened) recent.opened(opened);
      go(r.href);
    } else if ("pending" in r) setPending({ id: r.pending, title: r.title });
    else setMessage(r.message);
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!value.trim()) return setMessage("Paste a Cadenza link first.");
    void open.run(value);
  };
  return (
    <div className="pg">
      <h1>Open a link</h1>
      <form className="form" onSubmit={submit} noValidate>
        <TextField
          id="open-link"
          label="A Cadenza link someone sent you"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          placeholder="https://cadenza.example.com/a/…"
          autoComplete="off"
          // eslint-disable-next-line jsx-a11y/no-autofocus -- the page exists to take one pasted link
          autoFocus
        />
        {message && (
          <p className="error" role="alert">
            {message}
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
          <Button variant="pri" type="submit" busy={open.busy}>
            Open
          </Button>
        </div>
      </form>
    </div>
  );
}
