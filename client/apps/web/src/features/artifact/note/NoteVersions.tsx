// A note's versions: the line that names the one the text was made from, and the list behind it, where an earlier
// version can be read and put back.
import { PlainError } from "@cadenza/app-transport";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  agoText,
  olderVersion,
  putBackWords,
  putVersionBack,
  versionLine,
  writersOf,
  type DraftText,
  type NoteOwner,
} from "@cadenza/app-state";
import type { PostView, ThreadView } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { MarkdownPreview } from "../editor/MarkdownPreview.tsx";

function useVersions(artifactId: string, version: number) {
  const { client } = useServices();
  const [view, setView] = useState<ThreadView>();
  const [error, setError] = useState<unknown>(null);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let live = true;
    client.call("thread-view", { params: { id: artifactId } }).then(
      (v) => live && setView(v),
      (e: unknown) => live && setError(e),
    );
    return () => {
      live = false;
    };
  }, [client, artifactId, version, attempt]);
  const again = useCallback(() => {
    setError(null);
    setAttempt((n) => n + 1);
  }, []);
  return { view, error, again };
}

/** "v7 · you" in the page's top line; it opens the list. */
function Line({ artifactId, owner, version, onOpen }: { artifactId: string; owner?: NoteOwner; version: number; onOpen: () => void }) {
  const { view } = useVersions(artifactId, version);
  const post = view?.posts.find((p) => p.seq === version);
  const line = versionLine(version, post?.made_by, view && writersOf(view, owner)(post));
  return (
    <button type="button" className="cz-link cz-note-version" onClick={onOpen} aria-label={`Versions, now ${line}`}>
      {view ? line : `v${version}`}
    </button>
  );
}

interface Props {
  artifactId: string;
  /** Whose note it is, when it is somebody else's. */
  owner?: NoteOwner;
  /** The version to read, or the list. */
  show: number | "list";
  onClose: () => void;
  /** Runs before a version is put back: what was typed is saved and kept first, or it throws. Gives that text and its version. */
  before: () => Promise<{ text: DraftText; version?: number } | undefined>;
  /** Runs after: the editor takes the text now. */
  after: () => void;
}

export function NoteVersions({ artifactId, owner, show, onClose, before, after }: Props) {
  const { client, toaster, resolveFile } = useServices();
  const [at, setAt] = useState(show);
  const { view, error, again } = useVersions(artifactId, 0);
  const of = owner && artifactId;
  const files = useCallback((sha: string, name?: string) => resolveFile(sha, name, of), [resolveFile, of]);
  const who = view && writersOf(view, owner);
  const posts = [...(view?.posts ?? [])].sort((a, b) => b.seq - a.seq);
  const post = posts.find((p) => p.seq === at);
  const top = useRef<HTMLElement>(null);
  // Another version starts at its first line and its buttons, not as far down as the page before it was read.
  useLayoutEffect(() => {
    const el = top.current;
    el?.focus({ preventScroll: true });
  }, [at]);
  useLayoutEffect(() => {
    const el = top.current;
    if (!el) return;
    const header = el.closest(".cz-editor")?.querySelector("header")?.getBoundingClientRect().bottom ?? 0;
    const first = el.querySelector("li") ?? el.querySelector(".cz-older");
    if (el.getBoundingClientRect().top < header || (first && first.getBoundingClientRect().bottom > window.innerHeight)) {
      el.style.scrollMarginTop = `${header}px`;
      el.scrollIntoView();
    }
  }, [at, view]);
  const put = useAction(async (postId: string) => {
    const seen = posts[0]?.seq ?? 0;
    const mine = await before();
    // Read again: saving may have added a version of what was typed here. Any other new one the person hasn't seen, also
    // one with the same words: its pictures can be others.
    const now = await client.call("thread-view", { params: { id: artifactId } });
    const isMine = (p: PostView) => p.seq === mine?.version && p.made_by?.kind !== "agent" && (p.summary ?? "") === mine.text.body;
    if (now.posts.some((p) => p.seq > seen && !isMine(p))) {
      again();
      throw new PlainError(putBackWords.newer);
    }
    const older = olderVersion(now, postId);
    if (!older) {
      toaster.show("This version is the text now.");
      return;
    }
    await putVersionBack(client, older);
    toaster.show(putBackWords.done(older));
    after();
    onClose();
  });
  return (
    <section className="cz-note-versions" aria-label="Versions" tabIndex={-1} ref={top}>
      <p className="cz-older">
        <button type="button" className="cz-link" onClick={onClose}>
          ‹ Back to writing
        </button>
        {post && (
          <button type="button" className="cz-link" onClick={() => setAt("list")}>
            All versions
          </button>
        )}
      </p>
      {!view && !error && <p className="cz-hint">Loading…</p>}
      <ErrorText error={error} onRetry={again} />
      {view && !post && (
        <ul className="cz-note-vlist">
          {posts.map((p) => (
            <li key={p.id}>
              <button type="button" className="cz-link" onClick={() => setAt(p.seq)}>
                <span>{versionLine(p.seq, p.made_by, who?.(p))}</span> <time>{agoText(p.created_at)}</time>
              </button>
            </li>
          ))}
        </ul>
      )}
      {post && (
        <>
          <p className="cz-older">
            <span>
              {versionLine(post.seq, post.made_by, who?.(post))} · {agoText(post.created_at)}
            </span>
            <button type="button" className="cz-link" disabled={put.busy} onClick={() => void put.run(post.id)}>
              {putBackWords.action}
            </button>
          </p>
          <ErrorText error={put.error} />
          <h2 className="cz-note-vtitle">{post.title}</h2>
          <MarkdownPreview
            body={post.summary ?? ""}
            files={post.attachments.flatMap((a) => (a.file ? [a.file] : []))}
            resolveFile={files}
          />
        </>
      )}
    </section>
  );
}

NoteVersions.Line = Line;
