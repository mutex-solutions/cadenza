import { draftKey, sourceWords } from "@cadenza/app-state";
import { useCallback, useMemo, useState } from "react";
import { View } from "react-native";
import { SourceScope, useShell } from "../../app/shell";
import { useApp } from "../../context";
import { PHONE } from "../../lib/notes/store";
import { SwipeBack } from "../../ui/EdgeSwipe";
import { NoteScreen, type NotePlace } from "../note/NoteScreen";
import { useNotesFeature } from "../note/useNotesFeature";
import { CanvasScreen } from "./CanvasScreen";
import { unsavedCanvases } from "./unsavedCanvases";

interface Props {
  source: string;
  artifactId?: string;
  draftId?: string;
  /** A note's file on this phone. */
  noteKey?: string;
  /** Opened by the row of text that the draft's page kept on this phone, not saved yet. */
  unsaved?: boolean;
}

/**
 * The canvas editor in its place; another place or canvas is another editor. A source whose canvases save
 * themselves gets the note page, an older one the draft with Publish. A note with a file here is always the note page:
 * what waits in it is nowhere else. Text the draft's page could not save is shown by that page again, whatever the
 * source has since. A note of this phone only needs no source.
 */
export function CanvasPage(props: Props) {
  const { nav } = useShell();
  const back = useCallback(() => nav({ type: "pop" }), [nav]);
  const key = `${props.source}/${props.artifactId ?? props.draftId ?? props.noteKey ?? "new"}`;
  return (
    <SwipeBack onSwipe={back}>
      {props.source === PHONE ? (
        <NoteScreen key={key} at={{ place: PHONE, noteKey: props.noteKey }} />
      ) : (
        <SourceScope sourceId={props.source}>
          <OnSource key={key} {...props} pageKey={key} />
        </SourceScope>
      )}
    </SwipeBack>
  );
}

function OnSource(props: Props & { pageKey: string }) {
  const { client, sync, sourceId, files } = useApp();
  const { sources } = useShell();
  const notes = useNotesFeature(sourceId, client);
  const { artifactId } = props;
  // Asked once: the page takes the text as it opens. A published canvas has no row of its own for it.
  const [unsaved] = useState(
    () =>
      props.unsaved ||
      (!!artifactId &&
        unsavedCanvases.waiting(unsavedCanvases.owner(sourceId), client).some((w) => w.key === draftKey(undefined, artifactId))),
  );
  const current = sources.conns[sourceId]?.source;
  const name = current ? sourceWords(sources.list, current) : "";
  const place = useMemo<NotePlace>(() => ({ id: sourceId, name, client, sync, files }), [sourceId, name, client, sync, files]);
  if (notes === undefined && !props.noteKey && !unsaved) return <View testID="canvas-waiting" />;
  if ((!notes || unsaved) && !props.noteKey) return <CanvasScreen key={props.pageKey} artifactId={artifactId} draftId={props.draftId} />;
  return (
    <NoteScreen
      key={props.pageKey}
      at={{ place: sourceId, noteKey: props.noteKey, artifactId: props.artifactId, draftId: props.draftId }}
      place={place}
    />
  );
}
