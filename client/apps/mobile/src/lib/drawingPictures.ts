// The pictures of the drawings in a note's text, for the page that shows it: the phone can't draw a scene.
import { drawingPicture } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";

const filesOf = (all: PostView["attachments"]) => all.flatMap((a) => a.file ?? []);

/** The post with the picture of each drawing in its text that only another version of the note has. */
export function withPictures<P extends Pick<PostView, "attachments" | "summary_html">>(post: P, versions: readonly PostView[]): P {
  const { attachments, summary_html = "" } = post;
  const own = filesOf(attachments);
  const lost = own.filter((f) => summary_html.includes(`cadenza-file:${f.sha256}`) && !drawingPicture(own, f));
  const found = new Set(lost.flatMap((f) => drawingPicture(filesOf(versions.flatMap((v) => v.attachments)), f) ?? []));
  return found.size
    ? { ...post, attachments: [...attachments, ...[...found].map((file, i) => ({ index: attachments.length + i, file }))] }
    : post;
}
