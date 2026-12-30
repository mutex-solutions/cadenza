/** The line under the title of an artifact opened from a .cadenza file: who sent it, or for a copy saved from another source, what became of the original. */
import { useEffect, useState, useSyncExternalStore } from "react";
import { copyLine, isSavedCopy, sourceId, watchOriginal, type Original } from "@cadenza/app-state";
import type { FileOrigin } from "@cadenza/app-transport/api";
import { navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { artifactPath } from "./paths.ts";
import { sourceNames } from "../sources/sourceNames.ts";
import "../sources/registry.ts";

export function OriginLine({ origin }: { origin: FileOrigin }) {
  if (isSavedCopy(origin)) return <CopyLine origin={origin} source={origin.source} id={origin.artifact_id} />;
  return (
    <div className="cz-origin">
      From a file · <b>{origin.sender}</b> · read-only
    </div>
  );
}

function CopyLine({ origin, source, id }: { origin: FileOrigin; source: string; id: string }) {
  const services = useServices();
  const { sources } = services;
  const st = useSyncExternalStore(sources.subscribe, sources.getState);
  const home = sources.full.homeIds().includes(sourceId(source));
  const other = home ? undefined : st.sources.find((v) => v.source.id === sourceId(source));
  // Each source is asked with its own client, so only sources you are signed in to are asked, each with its own sign-in.
  const client = home ? (services.home ?? services).client : other && sources.scope(other.source.id)?.client;
  const [original, setOriginal] = useState<Original>({ is: "unknown" });
  useEffect(() => watchOriginal(client, id, origin.version, setOriginal), [client, id, origin.version]);
  const name = sourceNames(st).name(home ? "" : sourceId(source)) ?? sourceId(source);
  const signedOut = other?.status === "signed-out";
  const path = (home ? "" : `/sources/${encodeURIComponent(sourceId(source))}`) + artifactPath(id);
  return (
    <div className="cz-origin copy">
      <span>{copyLine(origin, name, original)}</span>
      {signedOut && !sources.full.noSignIn ? (
        <button type="button" className="cz-link" onClick={() => void sources.full.signIn(other.source.id)}>
          Sign in to {name} to open the original
        </button>
      ) : client && original.is !== "gone" ? (
        <button type="button" className="cz-link" onClick={() => navigate(path)}>
          Open original
        </button>
      ) : null}
    </div>
  );
}
