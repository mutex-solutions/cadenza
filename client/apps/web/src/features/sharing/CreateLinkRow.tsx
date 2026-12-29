/** A place a public link can live: named with its address, with Publish. */
import { newCopySync, type ShareRow } from "@cadenza/app-state";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { shareDestPref, syncNewCopiesPref } from "../../app/prefs.ts";
import { picturesStored } from "../../app/drawnPictures.ts";
import { useServices } from "../../app/services.tsx";
import { DestHead } from "./DestHead.tsx";

export function CreateLinkRow({
  id,
  row,
  version,
  latest,
  onDone,
}: {
  id: string;
  row: Extract<ShareRow, { kind: "create" }>;
  /** The version on screen to freeze; omitted means the latest. */
  version?: number;
  latest?: number;
  onDone: () => void;
}) {
  const { client } = useServices();
  const create = useAction(async () => {
    // A Public source that has made no public link yet sets itself up as a destination first.
    const hostId = row.hostId || (await client.call("share-host-here")).id;
    const sync = newCopySync(syncNewCopiesPref.get(), version, latest);
    await picturesStored();
    await client.call("copy-publish", { params: { id }, body: { host_id: hostId, sync, version } });
    shareDestPref.set(row.dest);
    onDone();
  });
  return (
    <li className="cz-dest" data-last={row.last || undefined}>
      <DestHead icon="globe" title={row.title} address={row.address} last={row.last}>
        {row.line}
      </DestHead>
      <div className="share-acts">
        <Button
          variant={row.start ? "pri" : "sec"}
          small
          busy={create.busy}
          aria-label={`Publish on ${row.name}`}
          data-share-start={row.start || undefined}
          onClick={() => void create.run()}
        >
          Publish
        </Button>
      </div>
      <ErrorText error={create.error} />
    </li>
  );
}
