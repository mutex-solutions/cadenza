// The download of an account export: its link, and in words how it went. The browser saves the file without telling the
// page, so after a click this asks the server until the export ends.
import { useEffect, useRef, useState } from "react";
import { exportSummary } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";

/** How often the page asks how the export goes. @internal exported for tests */
export const EXPORT_POLL_MS = 2000;

/** How many answers in a row may know nothing of the export (not started, or the server restarted). */
const MAX_UNKNOWN = 15;

const newId = () => Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => b.toString(16).padStart(2, "0")).join("");

export function useExportDownload() {
  const { client } = useServices();
  const [id] = useState(newId);
  // Each click asks anew; 0 until the first.
  const [clicks, setClicks] = useState(0);
  const [note, setNote] = useState("");
  const asking = useRef(false);
  useEffect(() => {
    if (clicks === 0) return;
    let unknown = 0;
    const stop = (text: string) => {
      setNote(text);
      clearInterval(timer);
    };
    const ask = async () => {
      if (asking.current) return;
      asking.current = true;
      try {
        const s = await client.call("account-export-status", { query: { id } });
        unknown = s.state === "unknown" ? unknown + 1 : 0;
        if (s.state === "done" || s.state === "failed") return stop(exportSummary(s));
      } catch {
        unknown++;
      } finally {
        asking.current = false;
      }
      if (unknown >= MAX_UNKNOWN) stop("This page can't tell whether the export is complete. Download it again.");
    };
    const timer = setInterval(() => void ask(), EXPORT_POLL_MS);
    return () => clearInterval(timer);
  }, [client, id, clicks]);
  return {
    href: `${client.baseUrl}/api/v1/account/export?id=${id}`,
    onClick: () => {
      setNote("Exporting. Keep this page open to see whether the export is complete.");
      setClicks((n) => n + 1);
    },
    note,
  };
}
