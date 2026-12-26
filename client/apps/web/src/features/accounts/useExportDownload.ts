// The download of an account export: its link, and in words how it went. The browser saves the file without telling the
// page, so after a click this asks the server until the export ends.
import { useEffect, useState, type MouseEvent } from "react";
import { exportSummary } from "@cadenza/app-state/web";
import { useServices } from "../../app/services.tsx";

/** How often the page asks how the export goes. @internal exported for tests */
export const EXPORT_POLL_MS = 2000;

/** How many answers in a row may know nothing of the export (not started, or the server restarted). */
const MAX_UNKNOWN = 15;

const newId = () => Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, "0")).join("");

export function useExportDownload() {
  const { client } = useServices();
  const href = (id: string) => `${client.baseUrl}/api/v1/account/export?id=${id}`;
  const [first] = useState(newId);
  // The last download's id; "" until the first click.
  const [id, setId] = useState("");
  const [note, setNote] = useState("");
  const [running, setRunning] = useState(false);
  useEffect(() => {
    if (!id) return;
    let unknown = 0;
    let asking = false;
    let over = false;
    const stop = (text: string) => {
      setNote(text);
      setRunning(false);
      clearInterval(timer);
    };
    const ask = async () => {
      if (asking) return;
      asking = true;
      try {
        const s = await client.call("account-export-status", { query: { id } });
        if (over) return;
        unknown = s.state === "unknown" ? unknown + 1 : 0;
        if (s.state === "done" || s.state === "failed" || s.state === "busy") return stop(exportSummary(s));
      } catch {
        unknown++;
      } finally {
        asking = false;
      }
      if (!over && unknown >= MAX_UNKNOWN) stop("This page can't tell how the export went. Download it again.");
    };
    const timer = setInterval(() => void ask(), EXPORT_POLL_MS);
    return () => {
      over = true;
      clearInterval(timer);
    };
  }, [client, id]);
  return {
    href: href(id || first),
    onClick: (e: MouseEvent<HTMLAnchorElement>) => {
      // The second click of a double click: the server would refuse it, and the browser list a failed download.
      if (e.detail > 1) return e.preventDefault();
      const next = newId();
      e.currentTarget.href = href(next); // the browser follows it right after this
      setNote("Exporting. Keep this page open to see what the server put in.");
      setRunning(true);
      setId(next);
    },
    note,
    /** From the click until the server says how the export ended, or this page gives up asking. */
    running,
  };
}
