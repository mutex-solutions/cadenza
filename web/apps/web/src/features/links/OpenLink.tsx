import { useState, type FormEvent } from "react";
import { NOT_A_LINK, linkOutcome, parseLink } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { artifactPath, navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

/** Where a link leads: an artifact path in this app, another page, or why it can't open. */
export type LinkResult = { path: string } | { href: string } | { message: string };

/**
 * Asks the server what a pasted link points at (R46).
 * @internal Exported for its tests.
 */
export async function resolveLink(client: Client, raw: string): Promise<LinkResult> {
  const link = parseLink(raw);
  if (!link) return { message: NOT_A_LINK };
  const out = linkOutcome(await client.call("link-resolve", { query: { url: link.url } }));
  if ("open" in out) return { path: artifactPath(out.open) };
  if ("visit" in out) return { href: out.visit };
  return { message: out.message };
}

/**
 * + → Open a link: paste a Cadenza link and the server says what it is. The
 * app never reads the clipboard on its own; the link comes only from what
 * you paste or type here (or ?url=).
 */
export default function OpenLinkPage({
  initial = "",
  go = (href: string) => location.assign(href),
}: {
  initial?: string;
  go?: (href: string) => void;
}) {
  const { client } = useServices();
  const [value, setValue] = useState(initial);
  const [message, setMessage] = useState("");
  const open = useAction(async (raw: string) => {
    setMessage("");
    const r = await resolveLink(client, raw);
    if ("path" in r) navigate(r.path);
    else if ("href" in r) go(r.href);
    else setMessage(r.message);
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void open.run(value);
  };
  return (
    <div className="legacy page-narrow stack">
      <h1>Open a link</h1>
      <form className="panel" onSubmit={submit}>
        <div className="field">
          <label htmlFor="open-link">A Cadenza link someone sent you.</label>
          <input
            id="open-link"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder="https://cadenza.example.com/a/…"
            autoComplete="off"
            // eslint-disable-next-line jsx-a11y/no-autofocus -- the page exists to take one pasted link
            autoFocus
          />
        </div>
        {message && (
          <p className="notice" role="alert">
            {message}
          </p>
        )}
        <ErrorText error={open.error} />
        <div className="row">
          <button className="primary" type="submit" disabled={open.busy || !value.trim()}>
            Open
          </button>
        </div>
      </form>
    </div>
  );
}
