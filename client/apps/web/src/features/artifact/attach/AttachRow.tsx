import { useEffect, useRef, useState } from "react";
import { attachWords, fileKind, fileState, isVideoFile, spokenFiles, type AttachedFile } from "@cadenza/app-state";
import { Icon } from "@cadenza/ui-web";
import type { Attached } from "./useAttached.ts";
import "./attach.css";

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
  return (
    <li className={bad ? "cz-att-file bad" : "cz-att-file"}>
      <Thumb file={file} source={attached.sourceOf(file.id)} />
      <span className="cz-att-file-text">
        <b>{name}</b>
        <small>{fileState(file)}</small>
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
      {(state === "failed" || state === "waits") && !file.refused && (
        <button
          type="button"
          className="cz-link"
          disabled={off}
          aria-label={attachWords.againLabel(name)}
          onClick={() => attached.retry(file.id)}
        >
          {attachWords.again}
        </button>
      )}
      {state === "gone" && (
        <button type="button" className="cz-link" disabled={off} aria-label={attachWords.addAgainLabel(name)} onClick={onAddAgain}>
          {attachWords.addAgain}
        </button>
      )}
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

/** Attach, and the files attached so far. needsWords: the files can't go alone. */
export default function AttachRow({ attached, off, needsWords }: { attached: Attached; off: boolean; needsWords: boolean }) {
  const input = useRef<HTMLInputElement>(null);
  /** The lost file that Add again is about. */
  const instead = useRef<string>(undefined);
  const { files, refused } = attached;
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
      <div className="cz-attach-row">
        <button type="button" className="cz-btn" disabled={off} onClick={() => open()}>
          <svg className="icon" width={16} height={16} viewBox="0 0 24 24" aria-hidden="true" focusable="false">
            <path d="M20 11.5l-8.2 8.2a5 5 0 0 1-7.1-7.1l8.5-8.5a3.5 3.5 0 0 1 5 5l-8.5 8.4a2 2 0 0 1-2.8-2.8l7.8-7.8" />
          </svg>
          {attachWords.attach}
        </button>
        <span className="cz-hint">{attachWords.pasteOrDrop}</span>
      </div>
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
      {files.length > 0 && (
        <p className="cz-hint">
          {needsWords ? attachWords.needsWords : attachWords.goesAlong}
          {files.some(isVideoFile) && ` ${attachWords.videos}`}
        </p>
      )}
      <p className="sr-only" aria-live="polite">
        {spokenFiles(files)}
      </p>
    </div>
  );
}
