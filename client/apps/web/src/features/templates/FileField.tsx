// One file of a form: chosen, shown by its name (a picture also small), and taken out again.
import { useEffect, useState } from "react";
import { S } from "@cadenza/strings";
import { errorLine } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

const ACCEPT: Record<string, string> = { picture: "image/*", video: "video/mp4", webpage: "text/html" };

/** The files chosen since the page loaded: the server gives an uploaded file out only once it is saved in something. */
const chosen = new Map<string, File>();

function Thumb({ file }: { file: FileRef }) {
  const { resolveFile } = useServices();
  const [url, show] = useState("");
  const hash = file.preview_sha256 ?? file.sha256;
  useEffect(() => {
    const mine = chosen.get(file.sha256);
    if (mine) {
      const own = URL.createObjectURL(mine);
      show(own);
      return () => URL.revokeObjectURL(own);
    }
    let live = true;
    resolveFile(hash).then(
      (u) => {
        if (live) show(u);
      },
      () => {}, // Its name still says which picture it is.
    );
    return () => {
      live = false;
    };
  }, [hash, file.sha256, resolveFile]);
  return url ? <img src={url} alt="" /> : null;
}

export function FileField(props: {
  id: string;
  name: string;
  type: string;
  value: FileRef | undefined;
  change: (file: FileRef | undefined) => void;
  busy: (delta: number) => void;
}) {
  const { id, name, type, value, change, busy } = props;
  const { upload } = useServices();
  const [error, fail] = useState("");
  if (value)
    return (
      <div className="file" id={id}>
        {type === "picture" && <Thumb key={value.sha256} file={value} />}
        <span>{value.name}</span>
        <button type="button" className="link" aria-label={`${S.templates.remove} ${value.name}`} onClick={() => change(undefined)}>
          {S.templates.remove}
        </button>
      </div>
    );
  return (
    <>
      <input
        id={id}
        aria-label={name}
        type="file"
        accept={ACCEPT[type] ?? ""}
        onChange={(e) => {
          const file = e.target.files?.[0];
          if (!file) return;
          busy(1);
          fail("");
          void upload([file])
            .then(
              ([ref]) => {
                if (ref) chosen.set(ref.sha256, file);
                change(ref);
              },
              (err) => fail(errorLine(err)),
            )
            .finally(() => busy(-1));
        }}
      />
      {error && <p role="alert">{error}</p>}
    </>
  );
}
