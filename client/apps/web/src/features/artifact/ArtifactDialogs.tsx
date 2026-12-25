import { deleteArtifact, exportTitle, shareVersions, showDeleted } from "@cadenza/app-state";
import type { PostView, ThreadSummary } from "@cadenza/app-transport/api";
import { land, LIBRARY_ROW } from "../../app/land.ts";
import { navigate } from "../../app/router.tsx";
import { ShareDialog } from "../sharing/index.ts";
import { useServices } from "../../app/services.tsx";
import { CommentDialog } from "./CommentDialog.tsx";
import { DeleteDialog } from "./DeleteDialog.tsx";
import { ExportDialog } from "./fileshare/ExportDialog.tsx";
import type { DialogName } from "./menuItems.ts";
import { SaveCopyDialog } from "./fileshare/SaveCopyDialog.tsx";
import type { Notify } from "./notify.ts";
import { artifactPath } from "./paths.ts";
import { placeQuery } from "./post/pagesHost.ts";
import { RenameDialog } from "./RenameDialog.tsx";
import type { AccessData } from "./useArtifactAccess.ts";
import { WhoCanReadDialog } from "./WhoCanReadDialog.tsx";

/** Whichever dialog the ⋯ menu (or its key) opened on an artifact. */
export function ArtifactDialogs({
  open,
  onClose,
  thread,
  post,
  posts,
  origin,
  access,
  agent,
  notify,
}: {
  open: DialogName | null;
  onClose: () => void;
  thread: ThreadSummary;
  post?: PostView;
  posts: PostView[];
  /** Set on a copy that came from someone else. */
  origin?: unknown;
  access: AccessData & { reload: () => Promise<void> };
  agent: string;
  notify: Notify;
}) {
  const { client, source, library, toaster } = useServices();
  const id = thread.id;
  switch (open) {
    case null:
      return null;
    case "who":
      return access.access ? (
        <WhoCanReadDialog
          access={access.access}
          level={access.level}
          names={access.names}
          artifact={{ kind: thread.kind, origin }}
          onClose={onClose}
          onChanged={() => void access.reload()}
        />
      ) : null;
    case "save-copy":
      return <SaveCopyDialog id={id} title={thread.title} onClose={onClose} />;
    case "export":
      return (
        <ExportDialog
          id={id}
          title={exportTitle(thread.title, posts, post?.seq)}
          version={post?.seq}
          onClose={onClose}
          onSaved={(name) => {
            onClose();
            notify.done(`Saved ${name}`);
          }}
        />
      );
    case "share":
      return (
        <ShareDialog
          id={id}
          title={thread.title}
          link={(source?.url ?? location.origin) + artifactPath(id) + placeQuery()}
          {...shareVersions(posts, post)}
          onClose={onClose}
        />
      );
    case "comment":
      return post ? <CommentDialog post={post} posts={posts} access={access} agent={agent} notify={notify} onClose={onClose} /> : null;
    case "rename":
      return (
        <RenameDialog
          title={thread.title}
          onClose={onClose}
          onRename={async (title) => {
            const before = thread.title;
            await client.call("artifact-rename", { params: { id }, body: { title } });
            onClose();
            notify.done("Renamed", () => client.call("artifact-rename", { params: { id }, body: { title: before } }));
          }}
        />
      );
    case "delete":
      return (
        <DeleteDialog
          title={thread.title}
          onClose={onClose}
          onDelete={async (withCopies) => {
            const deleted = await deleteArtifact(client, id, thread.title, withCopies).catch((error: unknown) => {
              if (withCopies) library.changed();
              throw error;
            });
            library.removed(id);
            navigate("/");
            land(LIBRARY_ROW);
            showDeleted(
              deleted,
              (text, undo) => toaster.show(text, undo),
              () => library.returned(id),
            );
          }}
        />
      );
  }
}
