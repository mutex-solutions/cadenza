/**
 * Save a copy: a frozen copy of an artifact on another source, kept on this server and owned by you. It reuses
 * export and open-a-file (the source signs a .cadenza file, this server opens it), so it needs no new API.
 */
import { sourceNames } from "../../sources/sourceNames.ts";
import { fileFrom } from "@cadenza/app-state";
import { downloadCopy, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { picturesStored } from "../../../app/drawnPictures.ts";
import { navigate } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { useSources } from "../../sources/useSources.ts";
import { Dialog } from "../ui/Dialog.tsx";

export function SaveCopyDialog({ id, title, onClose }: { id: string; title: string; onClose: () => void }) {
  const services = useServices();
  const home = services.home ?? services;
  const st = useSources();
  const homeName = sourceNames(st).name("") ?? st.homeName;
  const save = useAction(async () => {
    await picturesStored();
    const out = await services.client.call("artifact-export", { params: { id }, body: {} });
    const { client, source } = services;
    const places = { from: source?.url, own: home.client.baseUrl || location.origin };
    const copy = await downloadCopy(out.url, async (at) => !source || !!(await fileFrom(client, at, places)));
    const file = new File([copy], out.file.name, { type: "application/octet-stream" });
    const [ref] = (await home.upload([file])) as (FileRef | undefined)[];
    if (!ref) throw new PlainError("Couldn't save the copy here. Try again.");
    const opened = await home.client.call("artifact-file-open", {
      body: { file: ref, accept: true, source: services.source?.url },
    });
    onClose();
    home.toaster.show(`Saved a copy to ${homeName}`);
    if (opened.artifact_id) navigate(`/a/${encodeURIComponent(opened.artifact_id)}`);
  });
  return (
    <Dialog title="Save a copy" onClose={onClose}>
      <p className="cz-hint">
        <b className="cz-file-title">{title}</b>
      </p>
      <p className="cz-hint cz-copy-destination">A frozen copy you own, saved to {homeName}. It won't follow changes to the original.</p>
      <div className="cz-send two">
        <Button onClick={onClose}>Cancel</Button>
        <Button variant="pri" busy={save.busy} onClick={() => void save.run()} data-autofocus>
          Save
        </Button>
      </div>
      <ErrorText error={save.error} />
    </Dialog>
  );
}
