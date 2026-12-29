import { useState, type FormEvent } from "react";
import { cadenzaFileName, fileFrom } from "@cadenza/app-state";
import { PlainError } from "@cadenza/app-transport";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { picturesStored } from "../../../app/drawnPictures.ts";
import { useServices } from "../../../app/services.tsx";
import { Dialog } from "../ui/Dialog.tsx";

function download(url: string, name: string): void {
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.rel = "noopener";
  a.click();
}

/** ⋯ → Export as a file: the version shown (the latest when none is given) as one signed .cadenza file. */
export function ExportDialog({
  id,
  title,
  version,
  onClose,
  onSaved,
}: {
  id: string;
  title: string;
  version?: number;
  onClose: () => void;
  onSaved: (name: string) => void;
}) {
  const { client, source, home } = useServices();
  const [name, setName] = useState("");
  const save = useAction(async () => {
    await picturesStored();
    const out = await client.call("artifact-export", {
      params: { id },
      body: { sender_name: name.trim().normalize() || undefined, version },
    });
    // Another source's link is opened only where that source can keep a file.
    if (source && !(await fileFrom(client, out.url, { from: source.url, own: home?.client.baseUrl || location.origin })))
      throw new PlainError("Couldn't download the file. Try again.");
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
          <small>
            {title} · {version ? `Version ${version}` : "Latest version"} · signed, read-only when opened
          </small>
        </p>
        <input
          className="cz-field"
          aria-label="Your name, as the file shows it"
          placeholder="Your name (kept from last time if empty)"
          value={name}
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
