import { S } from "@cadenza/strings";
import type { MenuItem } from "./ui/Menu.tsx";

/** The dialogs the artifact ⋯ menu opens. */
export type DialogName = "comment" | "share" | "who" | "rename" | "delete" | "export" | "save-copy";

export interface MenuState {
  /** Your own upload or canvas. */
  own: boolean;
  kind?: string;
  unpublished?: boolean;
  /** Starred in the library. */
  starred?: boolean;
  /** The "Who can read this" line, e.g. "Only you". */
  access?: string;
  id: string;
  /** It lives on another source: Save a copy brings a frozen copy home. */
  elsewhere?: boolean;
  /** Yours to archive: not shared with you and not on another source. */
  archivable?: boolean;
  /** Archived: out of the library; Library ⋯ → Archived lists it. */
  archived?: boolean;
}

export interface MenuActions {
  open: (d: DialogName) => void;
  edit: () => void;
  copyId: () => void;
  togglePublished: () => void;
  toggleStar: () => void;
  toggleArchived: () => void;
}

/**
 * The artifact ⋯ menu (plan §5.4, §5.5: it is about the artifact only).
 * Comment is here, never a default button (R33); your own artifacts add
 * Edit, Rename, Unpublish and Delete. Archive (Restore when archived) is for
 * everything in your library that isn't shared with you.
 */
export function artifactMenu(s: MenuState, a: MenuActions): MenuItem[] {
  const items: (MenuItem | false)[] = [
    !s.own && { label: "Comment", hint: "c", onSelect: () => a.open("comment") },
    s.own && s.kind === "canvas" && { label: "Edit", hint: "e", onSelect: a.edit },
    { label: "Share", hint: "s", onSelect: () => a.open("share") },
    { label: "Who can read this", sub: s.access, hint: "w", onSelect: () => a.open("who") },
    {
      label: s.starred ? "Unstar" : "Star",
      sub: s.starred ? "Remove from Starred" : "Keep it at the top",
      hint: "*",
      onSelect: a.toggleStar,
    },
    !!s.elsewhere && { label: "Save a copy", sub: "A frozen copy you own", hint: "v", onSelect: () => a.open("save-copy") },
    { label: "Export as a file", sub: "One signed .cadenza file to send any way", hint: "x", onSelect: () => a.open("export") },
    { label: "Copy id for agents", sub: `cadenza open ${s.id}`, hint: "i", onSelect: a.copyId },
    s.own && { label: "Rename", hint: "r", onSelect: () => a.open("rename") },
    s.own && {
      label: s.unpublished ? "Publish again" : "Unpublish",
      sub: s.unpublished ? "Agents you allowed can read it again" : "Agents see nothing until you publish again",
      hint: "u",
      onSelect: a.togglePublished,
    },
    !!s.archivable && {
      label: s.archived ? S.menu.restore : S.menu.archive,
      sub: s.archived ? "Back in the library" : "Out of the library; Library ⋯ → Archived finds it",
      onSelect: a.toggleArchived,
    },
    s.own && { label: "Delete", sub: "Removes it for you and every agent", hint: "d", danger: true, onSelect: () => a.open("delete") },
  ];
  return items.filter((i): i is MenuItem => !!i);
}
