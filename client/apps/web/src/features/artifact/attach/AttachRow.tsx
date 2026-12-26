import { useEffect, useRef, useState } from "react";
import { attachNote, attachWords, fileKind, fileState, isVideoFile, spokenFiles, whyFailed, type AttachedFile } from "@cadenza/app-state";
import { Icon } from "@cadenza/ui-web";
import { AttachButton } from "./AttachButton.tsx";
import type { Attached } from "./useAttached.ts";

/** A small picture of a picture that was picked in this tab, else what kind of file it is. */
function Thumb({ file, source }: { file: AttachedFile; source?: File }) {
  const [url, setUrl] = useState<string>();
  const picture = source?.type.startsWith("image/") ? source : undefined;
  useEffect(() => {
    if (!picture) return;
    const made = URL.createObjectURL(picture);
    setUrl(made);
    return () => {
      setUrl(undefined);
      URL.revokeObjectURL(made);
    };
  }, [picture]);
  return (
    <span className="cz-att-file-pic" aria-hidden="true">
      {url ? <img src={url} alt="" onError={() => setUrl(undefined)} /> : fileKind(file).slice(0, 4)}
    </span>
  );
}

/** One attached file: its name, how far it is, and what to do with it. */
function FileBox({ file, attached, off, onAddAgain }: { file: AttachedFile; attached: Attached; off: boolean; onAddAgain: () => void }) {
  const { name, state } = file;
  const bad = state === "failed" || state === "gone";
  const again =
    state === "gone" ? attachWords.addAgain : (state === "failed" || state === "waits") && !file.refused ? attachWords.again : undefined;
  return (
    <li className={bad ? "cz-att-file bad" : "cz-att-file"}>
      <Thumb file={file} source={attached.sourceOf(file.id)} />
      <span className="cz-att-file-text">
        <b>{name}</b>
        <span className="cz-att-file-line">
          <small>{fileState(file)}</small>
          {again && (
            <button
              type="button"
              className="cz-link"
              disabled={off}
              aria-label={state === "gone" ? attachWords.addAgainLabel(name) : attachWords.againLabel(name)}
              onClick={state === "gone" ? onAddAgain : () => attached.retry(file.id)}
            >
              {again}
            </button>
          )}
        </span>
        {state === "up" && (
          <span
            className="cz-att-file-bar"
            role="progressbar"
            aria-label={attachWords.goingUp(name)}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={Math.round(file.part * 100)}
          >
            <span style={{ width: `${file.part * 100}%` }} />
          </span>
        )}
      </span>
      <button
        type="button"
        className="cz-icon-btn"
        disabled={off}
        aria-label={attachWords.remove(name)}
        onClick={(e) => {
          // The button goes with its file: the focus moves to the next file, or to Attach after the last.
          const box = e.currentTarget.closest("li");
          const near = (box?.nextElementSibling ?? box?.previousElementSibling)?.querySelector<HTMLElement>(".cz-icon-btn");
          (near ?? box?.closest(".cz-attach")?.querySelector<HTMLElement>(".cz-attach-row button"))?.focus();
          attached.remove(file.id);
        }}
      >
        <Icon name="close" />
      </button>
    </li>
  );
}

/** Attach, and the files attached so far. needsWords: the files can't go alone. said: what the form says went wrong. */
export default function AttachRow({
  attached,
  off,
  needsWords,
  said,
}: {
  attached: Attached;
  off: boolean;
  needsWords: boolean;
  said?: string;
}) {
  const input = useRef<HTMLInputElement>(null);
  /** The lost file that Add again is about. */
  const instead = useRef<string>(undefined);
  const { files, refused } = attached;
  const failed = whyFailed(files, said);
  const open = (lost?: string) => {
    instead.current = lost;
    input.current?.click();
  };
  return (
    <div className="cz-attach">
      {files.length > 0 && (
        <ul className="cz-att-file-list" aria-label={attachWords.list}>
          {files.map((f) => (
            <FileBox key={f.id} file={f} attached={attached} off={off} onAddAgain={() => open(f.id)} />
          ))}
        </ul>
      )}
      <AttachButton off={off} note={attachNote(files, needsWords)} onClick={() => open()} />
      <input
        ref={input}
        type="file"
        multiple
        hidden
        aria-label={attachWords.attach}
        onChange={(e) => {
          const picked = e.target.files ? [...e.target.files] : [];
          e.target.value = "";
          attached.add(picked, instead.current);
          instead.current = undefined;
        }}
      />
      {refused.length > 0 && (
        <div className="cz-attach-no" role="alert">
          {refused.map((why) => (
            <p key={why}>{why}</p>
          ))}
        </div>
      )}
      {failed.map((why) => (
        <p key={why} className="cz-attach-no">
          {why}
        </p>
      ))}
      {files.some(isVideoFile) && <p className="cz-hint">{attachWords.videos}</p>}
      <p className="sr-only" aria-live="polite">
        {spokenFiles(files)}
      </p>
    </div>
  );
}
