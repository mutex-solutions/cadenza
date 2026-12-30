import { useContext, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { StyleSheet } from "react-native";
import { Text } from "../../ui/Text";
import {
  agentLabel,
  artifactsBody,
  attachArtifactWords,
  commentRecipient,
  commentSaid,
  commentsOn,
  describeSpot,
  draftSpot,
  endSpotTry,
  filesMayWait,
  isPicture,
  madeByPerson,
  onDevice,
  onSpots,
  placeName,
  questionWords,
  queuedOf,
  saidIn,
  spotDraft,
  spotOnce,
  spotOnPart,
  stillThere,
  TakenBackError,
  whileSendingComment,
  wordsKey,
  type CommentPlace,
  type QueuedFile,
} from "@cadenza/app-state";
import type { PostView, ReplyView, Spot } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { useSendError } from "../../app/useWhenBack";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { SheetField } from "../../ui/SheetField";
import { unsent } from "../../lib/unsent";
import { ArtifactReminder } from "./attach/ArtifactReminder";
import { ArtifactsRow } from "./attach/ArtifactsRow";
import { AttachRow } from "./attach/AttachRow";
import { wordsPlace } from "./attach/attaching";
import { useAttached } from "./attach/useAttached";
import { SentReply } from "./reply/SentReply";
import { RecipientLine, useRecipient } from "./Recipient";
import { useSpotDraft } from "./useSpotDraft";
import { useWordsStore } from "./useWords";
import { WritersContext } from "./writers";

/** Where a comment goes: one post, and the spot picked on it, or the part or heading whose comment button was tapped. */
export interface CommentTarget {
  postId: string;
  spot?: Spot;
  label?: string;
}

/** What a comment on a target is about. */
const placeOf = ({ label = "", spot }: CommentTarget): CommentPlace => ({ label, ...(spot ? { spot } : {}) });

const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

function whereLine({ label, spot }: CommentPlace, post: PostView | undefined): string {
  if (spot && post && spotOnPart(spot)) return `On ${describeSpot(spot, post)}`;
  if (spot?.block) return `On “${describeSpot({ attachment: spot.attachment, block: spot.block }, post)}”`;
  if (label) return `On “${label}”`;
  return spot ? "On the spot you picked" : `On ${placeName({ label })}`;
}

/**
 * Comment on a part of the artifact: it pins on the block or spot you tapped, for the agent to read. Closing it keeps
 * what you wrote for that part.
 */
export function CommentSheet(props: {
  target: CommentTarget | null;
  /** The artifact's agent. */
  agent: string;
  /** The version the target is on: it names its parts, and a comment goes to the agent that made it, on your own version to the artifact's. */
  post?: PostView;
  /** The spot is on a picture that is open under the sheet. */
  overPicture?: boolean;
  /** What was said on the artifact: the comments on the same part show above the field. */
  replies?: ReplyView[];
  /** The person can only read the comments. */
  readOnly?: boolean;
  /** In somebody else's artifact: a comment may be another person's. */
  received?: boolean;
  /** Lets the person point at one spot of a picture, once the sheet is closed. */
  onPoint?: () => void;
  onClose: () => void;
  onSent: () => void;
  /** Keeps it with what waits to be sent, where there is something to send it with; to is the agent you picked. */
  onQueue?: (target: CommentTarget, text: string, to?: string, files?: QueuedFile[]) => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const { yours, reader } = useContext(WritersContext);
  const to = useRecipient((access) => (props.post ? commentRecipient(props.post, access, reader) : undefined), props.target);
  const agentReads = !to.line.who?.toPeople && (!yours || !madeByPerson(props.post) || !!to.sessionId);
  const { target } = props;
  const place = useMemo(() => target && placeOf(target), [target]);
  const draft = useMemo(() => target && place && { postId: target.postId, spot: draftSpot(place) }, [target, place]);
  const [text, setText] = useSpotDraft(draft);
  const store = useWordsStore();
  const [busy, setBusy] = useState(false);
  const spots = useMemo(() => onSpots(store), [store]);
  const at = draft && wordsKey.spot(draft.postId, draft.spot);
  const artifacts = useSyncExternalStore(unsent.subscribe, () => (at ? spots.read(at).artifacts : undefined));
  const filesAt = useMemo(() => draft && wordsPlace(onSpots(store), wordsKey.spot(draft.postId, draft.spot)), [store, draft]);
  const [error, setError] = useSendError(saidIn({ text, files: filesAt?.read(), artifacts }));
  const attached = useAttached(filesAt ?? undefined, () => setError(""));
  useEffect(() => {
    setError("");
    if (props.target) to.check();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once each time it opens
  }, [props.target]);
  const empty = !text.trim();
  // The words went because they arrived after all, or you took them out: what went wrong with them is over.
  useEffect(() => {
    if (empty) setError("");
  }, [empty, setError]);

  async function send() {
    if (!draft || !place) return;
    setBusy(true);
    setError("");
    const { postId, spot } = draft;
    const words = text.trim();
    const said = { post_id: postId, ...commentSaid(place, words), ...artifactsBody({ artifacts }), session_id: to.sessionId };
    let sendId: string | undefined;
    try {
      const files = attached.files.length ? await attached.settle() : [];
      const body = spotOnce(store, postId, spot, files.length ? { ...said, files } : said);
      sendId = body.send_id;
      await whileSendingComment(sendId, async () => {
        await onDevice(store);
        stillThere(await to.sent(client.call("add-reply", { body })));
      });
      const maker = props.post?.made_by?.agent && agentLabel(props.post.made_by.agent);
      toast(to.line.who?.toPeople ? "Comment added" : `Comment sent to ${to.other ?? (maker || props.agent)}`);
      endSpotTry(store, postId, spot, body.send_id, words);
      attached.sent();
      props.onSent();
      props.onClose();
    } catch (e) {
      if (sendId && e instanceof TakenBackError) endSpotTry(store, postId, spot, sendId);
      else if (sendId && at) {
        const kept = spots.read(at);
        if (kept.send_id === sendId) spots.keep(at, { ...kept, failed: "1" });
      }
      // Unless the artifact showed meanwhile that it arrived.
      if (spotDraft(store.read, postId, spot)) setError(e);
    } finally {
      setBusy(false);
    }
  }

  async function queue() {
    if (!target || !draft || !place) return;
    if (attached.files.length) {
      setBusy(true);
      setError("");
      try {
        await attached.settle();
        await filesMayWait(client, { files: filesAt?.read() });
      } catch (e) {
        return setError(e);
      } finally {
        setBusy(false);
      }
    }
    // What was changed while a file went up counts; without words left it stays in the field.
    const now = spotDraft(store.read, draft.postId, draft.spot).trim();
    if (!now) return;
    props.onQueue?.(target, commentSaid(place, now).text, to.other && to.sessionId, queuedOf({ files: filesAt?.read() }));
    // What waits has them now.
    filesAt?.keep(undefined, true);
    attached.queued();
    setText("");
    props.onClose();
  }

  const off = busy || empty || attached.goingUp || to.blocked;
  const said = target && place ? commentsOn(props.replies ?? [], target.postId, place) : [];
  const comments =
    place && said.map((r) => <SentReply key={r.id} reply={r} post={props.post} listed={place} received={props.received} colors={colors} />);
  const title = place && target?.label !== undefined ? capital(placeName(place)) : "Comment";
  if (props.readOnly)
    return (
      <Sheet visible={target !== null} title={title} onClose={props.onClose} testID="comment-sheet">
        {comments}
      </Sheet>
    );
  // The title says which part it is; a spot on it, or a place without a title, is said here.
  const named = place && target?.label && !(place.spot && spotOnPart(place.spot));
  return (
    <Sheet
      visible={props.target !== null}
      title={title}
      clear={props.overPicture}
      onClose={props.onClose}
      testID="comment-sheet"
      footer={
        <>
          {artifacts ? (
            <ArtifactReminder artifacts={artifacts} />
          ) : props.onQueue ? (
            <Button testID="comment-queue" title={questionWords.addToQueue} disabled={off} onPress={() => void queue()} />
          ) : null}
          <Button title="Send" kind="accent" busy={busy} disabled={off} onPress={() => void send()} testID="comment-send" />
        </>
      }
    >
      {comments}
      <Text style={[styles.hint, { color: colors.text2 }]}>
        {place && !named ? `${whereLine(place, props.post)}. ` : ""}
        {agentReads && "The agent reads it with this version."}
      </Text>
      <SheetField label="Comment" value={text} onChangeText={setText} multiline placeholder="Write a comment" testID="comment-text" />
      {props.onPoint && !props.overPicture && props.post && place && isPicture(props.post, place) ? (
        <Button
          title={place.spot && spotOnPart(place.spot) ? "Point again" : "Point at a spot"}
          onPress={() => {
            props.onClose();
            props.onPoint?.();
          }}
          testID="comment-point"
        />
      ) : null}
      <AttachRow attached={attached} off={busy} needsWords={empty} said={error}>
        <ArtifactsRow
          words={{ artifacts }}
          reminderInFooter
          off={busy}
          onChange={(next) => {
            setError("");
            if (at) spots.keep(at, { ...spots.read(at), artifacts: next, failed: undefined });
          }}
        />
      </AttachRow>
      {artifacts && props.onQueue ? <Text style={[styles.hint, { color: colors.text2 }]}>{attachArtifactWords.notQueued}</Text> : null}
      <RecipientLine {...to.line} />
      {error ? <Note tone="error">{error}</Note> : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  hint: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
});
