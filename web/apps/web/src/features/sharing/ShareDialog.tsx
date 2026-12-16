/**
 * Share (plan §3.10, §5.8, R25–R41): a link on your own server, a frozen
 * public copy on a share host, or a copy sent to a person; then every copy
 * you sent of this artifact, each with Update copy, Keep in sync and Remove.
 */
import { useCallback, useEffect, useState } from "react";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { Dialog, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { CopyRow } from "./CopyRow.tsx";
import { OwnLink } from "./OwnLink.tsx";
import { PublicLinkForm } from "./PublicLinkForm.tsx";
import { SendForm } from "./SendForm.tsx";

export function ShareDialog({
  id,
  title,
  link,
  version,
  latest,
  onClose,
}: {
  id: string;
  title: string;
  link: string;
  /** The round on screen; omitted when the artifact has no selected round. */
  version?: number;
  /** The number of published versions, for showing which round is shared. */
  latest?: number;
  onClose: () => void;
}) {
  const { client } = useServices();
  const [hosts, setHosts] = useState<ShareHost[]>([]);
  const [copies, setCopies] = useState<SentCopy[]>([]);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    Promise.all([client.call("share-hosts"), client.call("artifact-copies", { params: { id } })]).then(([h, c]) => {
      setHosts(h.hosts);
      setCopies(c.copies);
    }, setError);
  }, [client, id]);
  useEffect(load, [load]);
  return (
    <Dialog title="Share" onClose={onClose}>
      <p className="cz-hint">Send “{title}” to a person, or make a read-only public link.</p>
      {version !== undefined && latest !== undefined && latest > 0 ? (
        <p className="cz-hint">
          Sharing version {version} of {latest}
        </p>
      ) : null}
      <OwnLink link={link} />
      <PublicLinkForm id={id} hosts={hosts} version={version} latest={latest} onDone={load} />
      <SendForm id={id} hosts={hosts} version={version} onDone={load} />
      {copies.length > 0 && (
        <ul className="cz-copies" aria-label="Copies you sent">
          {copies.map((c) => (
            <CopyRow key={c.id} copy={c} onChanged={load} />
          ))}
        </ul>
      )}
      <ErrorText error={error} />
    </Dialog>
  );
}
