import { useMemo, useState } from "react";
import { agentLabel, artifactCrumbs, artifactMeta, isOwnArtifact, ruleLabel } from "@cadenza/app-state";
import { Link, navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { OpenInCadenza } from "../links/OpenInCadenza.tsx";
import { ArtifactBody } from "./ArtifactBody.tsx";
import { ArtifactDialogs } from "./ArtifactDialogs.tsx";
import { ArtifactHeader } from "./ArtifactHeader.tsx";
import { copyText } from "./clipboard.ts";
import { useKeys } from "./keys.ts";
import { artifactMenu, type DialogName } from "./menuItems.ts";
import type { Notify } from "./notify.ts";
import { artifactPath, editPath } from "./paths.ts";
import { RequestCards } from "./RequestCards.tsx";
import { Toast } from "./ui/Toast.tsx";
import { useToast } from "./ui/useToast.ts";
import { useArtifactAccess } from "./useArtifactAccess.ts";
import { useArtifactView } from "./useArtifactView.ts";
import "./artifact.css";

/**
 * Reading one artifact (plan §5.2, §5.4): the path header and ⋯ menu, the
 * title, who can read it when that isn't the default, the cards when an
 * agent asks, then the artifact itself.
 */
export default function ArtifactPage({ id }: { id: string }) {
  const { client } = useServices();
  const { view, error, refresh } = useArtifactView(id);
  const access = useArtifactAccess(id);
  const { toast, show, runUndo } = useToast();
  const [dialog, setDialog] = useState<DialogName | null>(null);
  const [pickedRound, setRound] = useState<number | null>(null);

  const reloadAccess = access.reload;
  const notify: Notify = useMemo(() => {
    const changed = () => {
      refresh();
      void reloadAccess();
    };
    const undoThen = (undo: () => Promise<void>) => async () => {
      await undo();
      changed();
    };
    return {
      changed,
      done: (text, undo) => {
        show(text, undo && undoThen(undo));
        changed();
      },
    };
  }, [refresh, reloadAccess, show]);

  const t = view?.thread;
  const own = !!t && isOwnArtifact(t);
  const accessText = access.access && ruleLabel(access.access, access.level, access.names);
  const menu = artifactMenu(
    { own, kind: t?.kind, unpublished: t?.unpublished, access: accessText, id },
    {
      open: setDialog,
      edit: () => navigate(editPath(id)),
      copyId: () => void copyText(`cadenza open ${id}`).then((ok) => show(ok ? "Copied" : "Your browser didn't allow copying")),
      togglePublished: () => {
        const op = t?.unpublished ? "artifact-publish" : "artifact-unpublish";
        const back = t?.unpublished ? "artifact-unpublish" : "artifact-publish";
        void client.call(op, { params: { id } }).then(
          () => notify.done(t?.unpublished ? "Published again" : "Unpublished", () => client.call(back, { params: { id } })),
          (e: unknown) => show(e instanceof Error ? e.message : String(e)),
        );
      },
    },
  );
  // An open review takes c for Change… (plan §5.6); the menu keeps the rest.
  const reviewOpen = !!view?.questions.some((q) => q.review && q.status === "open");
  const menuKeys = menu.filter((m) => m.hint && !(reviewOpen && m.hint === "c")).map((m) => [m.hint as string, m.onSelect]);
  useKeys(Object.fromEntries(menuKeys), !!view && !dialog);

  if (!view || !t) {
    return error ? (
      <div className="cz-col">
        <ErrorText error={error} />
        <Link to="/">Back to the library</Link>
      </div>
    ) : (
      <p className="cz-muted cz-col">Loading…</p>
    );
  }

  const agent = agentLabel(t.agent);
  const round = pickedRound ?? view.posts.length - 1;
  return (
    <div className="cz-art">
      <ArtifactHeader crumbs={artifactCrumbs(t)} menu={menu} />
      <div className="cz-col">
        <h1 tabIndex={-1}>{t.title}</h1>
        <div className="cz-tempo">{artifactMeta(t)}</div>
        {view.origin && (
          <div className="cz-origin">
            From a file · <b>{view.origin.sender}</b> · read-only
          </div>
        )}
        {!own && t.status === "active" && <div className="cz-state">Still working</div>}
        {access.access && access.access.rule !== "follow" && (
          <button type="button" className="cz-access-line" onClick={() => setDialog("who")}>
            Readable by <b>{accessText}</b>
          </button>
        )}
        {t.unpublished && (
          <div className="cz-unpub">
            Unpublished. Agents you allowed see nothing until you publish again.
            <button type="button" className="cz-link" onClick={menu.find((m) => m.hint === "u")?.onSelect}>
              Publish again
            </button>
          </div>
        )}
        <OpenInCadenza path={artifactPath(id)} />
        <RequestCards view={view} access={access} agent={agent} keys={!dialog} notify={notify} />
        <ArtifactBody posts={view.posts} replies={view.replies} round={round} onRound={setRound} keys={!dialog} />
      </div>
      <ArtifactDialogs
        open={dialog}
        onClose={() => setDialog(null)}
        thread={t}
        post={view.posts[round]}
        access={access}
        agent={agent}
        notify={notify}
      />
      <Toast toast={toast} onUndo={runUndo} />
    </div>
  );
}
