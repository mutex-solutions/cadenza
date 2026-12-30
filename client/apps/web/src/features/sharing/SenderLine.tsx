/** A remote sender may need the full name field. Size its place with the same words, even at large text sizes. */
import { useState, type ReactNode } from "react";
import type { NameLine } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { SeenAs } from "../names/SeenAs.tsx";
import { useQuietSpace } from "./useQuietSpace.ts";
import { HostRetry } from "./HostRetry.tsx";

const missed = (retry: () => void) => <HostRetry subject={S.names.title} error={S.names.title} retry={retry} />;

export function SenderLine({
  line,
  host,
  here,
  server,
  children,
}: {
  children?: ReactNode;
  line?: NameLine;
  host: string;
  here: string;
  server?: string;
}) {
  const [read, setRead] = useState("");
  const { start, reserve } = useQuietSpace(!!host && (!line || read !== host));
  const name = line && <SeenAs onRead={setRead} line={line} kind="send" retry={host ? missed : undefined} host={host} here={here} />;
  if (!host) return name;
  return (
    <div className="share-slot share-sender">
      {reserve && (
        <div ref={start} className="share-space fld" aria-hidden="true">
          <span className="fld-l" data-line={S.names.seen.send} />
          <span className="field" />
          <span className="fld-h" data-line={S.names.choose(server)} />
        </div>
      )}
      {name ?? children}
    </div>
  );
}
