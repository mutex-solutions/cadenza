import { sourceWords } from "@cadenza/app-state";
import { useCallback, useMemo } from "react";
import { View } from "react-native";
import { SourceScope, useShell } from "../../app/shell";
import { useApp } from "../../context";
import { PHONE } from "../../lib/notes/store";
import { SwipeBack } from "../../ui/EdgeSwipe";
import { NoteScreen, type NotePlace } from "../note/NoteScreen";
import { useNotesFeature } from "../note/useNotesFeature";
import { CanvasScreen } from "./CanvasScreen";

interface Props {
  source: string;
  artifactId?: string;
  draftId?: string;
  /** A note's file on this phone. */
  noteKey?: string;
}

/**
 * The canvas editor in its place; another place or canvas is another editor. A source whose canvases save
 * themselves gets the note page, an older one the draft with Publish. A note with a file here is always the note page:
 * what waits in it is nowhere else. A note of this phone only needs no source.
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
          <OnSource {...props} pageKey={key} />
        </SourceScope>
      )}
    </SwipeBack>
  );
}

function OnSource(props: Props & { pageKey: string }) {
  const { client, sync, sourceId, files } = useApp();
  const { sources } = useShell();
  const notes = useNotesFeature(sourceId, client);
  const current = sources.conns[sourceId]?.source;
  const name = current ? sourceWords(sources.list, current) : "";
  const place = useMemo<NotePlace>(() => ({ id: sourceId, name, client, sync, files }), [sourceId, name, client, sync, files]);
  if (notes === undefined && !props.noteKey) return <View testID="canvas-waiting" />;
  if (!notes && !props.noteKey) return <CanvasScreen key={props.pageKey} artifactId={props.artifactId} draftId={props.draftId} />;
  return (
    <NoteScreen
      key={props.pageKey}
      at={{ place: sourceId, noteKey: props.noteKey, artifactId: props.artifactId, draftId: props.draftId }}
      place={place}
    />
  );
}
