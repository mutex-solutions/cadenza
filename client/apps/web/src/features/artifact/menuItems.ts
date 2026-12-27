import { leaveWords, publishedHint } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { MenuItem } from "./ui/Menu.tsx";

export type DialogName =
  "comment" | "share" | "who" | "trace" | "rename" | "delete" | "export" | "save-copy" | "leave" | "members" | "people";

export interface MenuState {
  /** Your own upload or canvas. */
  own: boolean;
  /** Its text is yours to change: your canvas, or somebody else's you can edit. */
  writable?: boolean;
  /** Somebody gets a comment on the version shown: not on a copy, and on your canvas only where an agent made it. */
  heard?: boolean;
  unpublished?: boolean;
  starred?: boolean;
  /** Which agents can read it, e.g. "Only you", and whether people can too, which its line then tells apart. */
  access?: { readers: string; shared?: boolean };
  id: string;
  /** The server lets you read who did what on it. */
  trace?: boolean;
  /** It lives on another source: Save a copy brings a frozen copy home. */
  elsewhere?: boolean;
  /** Yours to archive: not shared with you and not on another source. */
  archivable?: boolean;
  /** Archived: out of the library; Library ⋯ → Archived lists it. */
  archived?: boolean;
  /** Somebody else's: only its owner shares, exports, renames or archives it. */
  received?: boolean;
  /** Somebody else's for certain: you can leave it. */
  leave?: boolean;
  /** It only holds a question: there is no Share. */
  nothingToShare?: boolean;
}

export interface MenuActions {
  download?: () => void;
  open: (d: DialogName) => void;
  edit: () => void;
  copyId: () => void;
  copyLink: () => void;
  togglePublished: () => void;
  toggleStar: () => void;
  toggleArchived: () => void;
}

const accessSub = ({ readers, shared }: NonNullable<MenuState["access"]>) => (shared ? S.member.readBy(readers, true) + readers : readers);

/** The artifact ⋯ menu, about the artifact only; Comment here is about the whole version, beside the button of each part. */
export function artifactMenu(s: MenuState, a: MenuActions): MenuItem[] {
  const items: (MenuItem | false)[] = [
    !!s.heard && { label: "Comment", hint: "c", onSelect: () => a.open("comment") },
    !!s.writable && { label: "Edit", hint: "e", onSelect: a.edit },
    !s.received &&
      (s.nothingToShare
        ? { label: S.menu.nothingToShare, disabled: true, onSelect: () => {} }
        : { label: "Share", hint: "S", onSelect: () => a.open("share") }),
    { label: S.menu.copyLink, hint: "y", onSelect: a.copyLink },
    !s.received && {
      label: S.menu.whoCanRead,
      sub: s.access && accessSub(s.access),
      readers: s.access?.readers,
      hint: "w",
      onSelect: () => a.open("who"),
    },
    !!s.trace && { label: "Trace", sub: "Who did what, and when", onSelect: () => a.open("trace") },
    {
      label: s.starred ? "Unstar" : "Star",
      sub: s.starred ? "Remove from Starred" : "Keep it at the top",
      hint: "s",
      onSelect: a.toggleStar,
    },
    // Not v: on the page that key goes to the versions.
    !!s.elsewhere && { label: "Save a copy", sub: "A frozen copy you own", hint: "p", onSelect: () => a.open("save-copy") },
    !s.received && {
      label: "Export as a file",
      sub: "One signed .cadenza file to send any way",
      hint: "x",
      onSelect: () => a.open("export"),
    },
    !s.received && { label: "Copy id for agents", sub: `cadenza open ${s.id}`, hint: "i", onSelect: a.copyId },
    s.own && { label: "Rename", hint: "r", onSelect: () => a.open("rename") },
    s.own && {
      label: s.unpublished ? "Publish again" : "Unpublish",
      sub: publishedHint(s.unpublished),
      hint: "u",
      onSelect: a.togglePublished,
    },
    !!s.archivable && {
      label: s.archived ? S.menu.restore : S.menu.archive,
      sub: s.archived ? "Back in the library" : "Hides it from the library. Find it under Library ⋯ → Archived",
      onSelect: a.toggleArchived,
    },
    !!a.download && { label: "Download", onSelect: a.download },
    s.own && { label: "Delete", sub: "Removes it for you and every agent", hint: "d", danger: true, onSelect: () => a.open("delete") },
    !!s.leave && { label: leaveWords.action, sub: "You can't open it any more", danger: true, onSelect: () => a.open("leave") },
  ];
  return items.filter((i): i is MenuItem => !!i);
}
