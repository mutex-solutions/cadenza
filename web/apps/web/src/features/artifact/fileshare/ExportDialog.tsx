import { useState, type FormEvent } from "react";
import { useServices } from "../../../app/services.tsx";
import { ErrorText } from "../../../components/ErrorText.tsx";
import { useAction } from "../../../lib/useAsync.ts";
import { Dialog } from "../ui/Dialog.tsx";

/**
 * The file name an export gets, as the server names it.
 * @internal Exported for its tests.
 */
export function cadenzaFileName(title: string): string {
  const slug = title
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "")
    .slice(0, 40)
    .replace(/-+$/, "");
  return `${slug || "artifact"}.cadenza`;
}

/** Saves a link's file in the browser. */
function download(url: string, name: string): void {
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.rel = "noopener";
  a.click();
}

/**
 * ⋯ → Export as a file (R77, ADR-0021): the latest version as one signed
 * .cadenza file to send any way at all.
 */
export function ExportDialog({
  id,
  title,
  onClose,
  onSaved,
}: {
  id: string;
  title: string;
  onClose: () => void;
  onSaved: (name: string) => void;
}) {
  const { client } = useServices();
  const [name, setName] = useState("");
  const save = useAction(async () => {
    const out = await client.call("artifact-export", { params: { id }, body: { sender_name: name.trim() || undefined } });
    download(out.url, out.file.name);
    onSaved(out.file.name);
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void save.run();
  };
  return (
    <Dialog title="Export as a file" onClose={onClose}>
      <form onSubmit={submit}>
        <p className="cz-file-line">
          <b className="mono">{cadenzaFileName(title)}</b>
          <small>{title} · signed, read-only when opened</small>
        </p>
        <input
          className="cz-field"
          aria-label="Your name, as the file shows it"
          placeholder="Your name (kept from last time if empty)"
          value={name}
          maxLength={80}
          onChange={(e) => setName(e.target.value)}
        />
        <p className="cz-hint">
          Send it any way you like: AirDrop, email, chat, USB. Whoever receives it can open it in Cadenza, and can pass it on like any file.
        </p>
        <ErrorText error={save.error} />
        <button type="submit" className="cz-btn primary wide" disabled={save.busy} data-autofocus>
          Save file
        </button>
      </form>
    </Dialog>
  );
}
