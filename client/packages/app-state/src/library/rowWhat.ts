// What an artifact is, in one line: for Recently viewed and an opened artifact. The library's rows say it with facts.ts.
import { fileSize } from "../fileSize.ts";
import { templateLabel, type RowItem } from "./rowkind.ts";

/** Files as a row names them: "PDF · 12 pages · 2.4 MB", "3 files · 8 MB". */
function filesText(f: NonNullable<RowItem["files"]>): string {
  if (f.count > 1) return `${f.count} files · ${fileSize(f.size)}`;
  return [f.ext.toUpperCase(), f.meta, fileSize(f.size)].filter(Boolean).join(" · ");
}

/** The line under the title: "Before & after · version 2", "PDF · 12 pages · 2.4 MB", "Note · version 3". */
export function rowWhat(it: RowItem): string {
  if (it.kind === "drawing") return `Drawing · version ${it.posts - (it.question_posts ?? 0)}`;
  if (it.kind === "upload") return it.files ? filesText(it.files) : "File";
  if (it.kind === "canvas") {
    if (it.canvas_version === undefined) return "Note";
    return `Note · ${it.canvas_version > 0 ? `version ${it.canvas_version}` : "not published"}`;
  }
  // Files an agent posted as they are ("cadenza post shot.png") are named like an upload.
  const parts = [it.template ? it.template_title || templateLabel(it.template) : it.files ? filesText(it.files) : ""];
  // As the version tabs count; a server that doesn't tell the questions apart counts them too.
  const versions = it.posts - (it.question_posts ?? 0);
  if (versions > 1) parts.push(`version ${versions}`);
  if (it.status === "changes_requested") parts.push("changes requested");
  return parts.filter(Boolean).join(" · ");
}
