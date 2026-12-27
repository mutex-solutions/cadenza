// One file of a form: chosen, shown by its name (a picture also small), and taken out again.
import { useEffect, useRef, useState } from "react";
import { S } from "@cadenza/strings";
import { errorLine } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { chosenLink, keepChosen } from "./chosenFiles.ts";
import { RemoveButton } from "./RemoveButton.tsx";

const ACCEPT: Record<string, string> = { picture: "image/*", video: "video/mp4", webpage: "text/html" };

function Thumb({ file }: { file: FileRef }) {
  const { resolveFile } = useServices();
  const own = chosenLink(file.sha256);
  const [url, show] = useState(own);
  const hash = file.preview_sha256 ?? file.sha256;
  useEffect(() => {
    if (own) return;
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
  }, [hash, own, resolveFile]);
  return <div className="thumb">{url && <img src={url} alt="" />}</div>;
}

export function FileField(props: {
  id: string;
  type: string;
  value: FileRef | undefined;
  change: (file: FileRef | undefined) => void;
  busy: (delta: number) => void;
}) {
  const { id, type, value, change, busy } = props;
  const { upload, toaster } = useServices();
  const here = useRef(false);
  useEffect(() => {
    here.current = true;
    return () => void (here.current = false);
  }, []);
  const [error, fail] = useState("");
  if (value)
    return (
      <div className="file" id={id}>
        {type === "picture" && <Thumb key={value.sha256} file={value} />}
        <span>{value.name}</span>
        <RemoveButton what={value.name} press={() => change(undefined)} />
      </div>
    );
  return (
    <>
      <input
        id={id}
        className="pick"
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
                if (ref) keepChosen(ref.sha256, file);
                change(ref);
              },
              (err) => {
                fail(errorLine(err));
                // Whoever left the form meanwhile would not know that it is missing there.
                if (!here.current) toaster.news(S.templates.notUp(file.name));
              },
            )
            .finally(() => busy(-1));
        }}
      />
      <label className="btn" htmlFor={id}>
        {S.templates.chooseFile[type] ?? S.templates.chooseFile.file}
      </label>
      {error && <p role="alert">{error}</p>}
    </>
  );
}
