/** The views of Share about the artifact itself: which one shows, what it is called, and where Back leads. */
import type { ReactNode } from "react";
import { personKey, sharedName, shareLinkTitle } from "@cadenza/app-state";
import type { ArtifactSharing, SentCopy, SharedWith, ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import type { Shared } from "../shared.ts";
import { LinksView } from "./LinksView.tsx";
import { LinkView } from "./LinkView.tsx";
import { NewLink } from "./NewLink.tsx";
import { PersonView } from "./PersonView.tsx";
import type { Sharing } from "./useSharing.ts";
import { WhoView } from "./WhoView.tsx";

/** link: the link the person was opened from. */
export type OriginalAt =
  { at: "who" } | { at: "person"; key: string; link?: string } | { at: "links" } | { at: "link"; id: string } | { at: "new-link" };

const VIEWS: readonly string[] = ["who", "person", "links", "link", "new-link"] satisfies OriginalAt["at"][];

export const isOriginal = (view: { at: string }): view is OriginalAt => VIEWS.includes(view.at);

export interface Place {
  title: string;
  content: ReactNode;
  back: () => void;
}

interface Around {
  what: Shared;
  sharing: Sharing;
  data: ArtifactSharing;
  copies: SentCopy[];
  go: (at: OriginalAt) => void;
  onClose: () => void;
  onGive: () => void;
  onPages: () => void;
  onCopies: () => void;
}

export function originalPlace(view: OriginalAt, around: Around): Place {
  const { data } = around;
  const person = view.at === "person" ? data.people.find((p) => personKey(p) === view.key) : undefined;
  if (view.at === "person" && person) return personPlace(person, view, around);
  const link = view.at === "link" ? data.links.find((l) => l.id === view.id) : undefined;
  if (link) return linkPlace(link, around);
  if (view.at === "new-link") return data.taken_down ? linksPlace(around) : newLinkPlace(around);
  // A link that was deleted elsewhere while it was open leads back to the list, and a person who left to the people.
  if (view.at === "links" || view.at === "link") return linksPlace(around);
  return whoPlace(around);
}

function personPlace(person: SharedWith, { key, link }: { key: string; link?: string }, { what, sharing, data, go }: Around): Place {
  const back = () => go(link ? { at: "link", id: link } : { at: "who" });
  return {
    // An address may be longer than a heading has room for: its first row says it whole.
    title: person.person ? sharedName(person) : S.shareOriginal.invite,
    content: (
      <PersonView
        key={key}
        id={what.id}
        person={person}
        links={data.links}
        onPut={(now) => sharing.putPerson(key, now)}
        onChanged={sharing.reload}
        onGone={(renewed, toCopy) => {
          sharing.dropPerson(key);
          if (renewed) sharing.put(renewed);
          sharing.reload();
          // The page of the link shows its address.
          if (renewed && toCopy) go({ at: "link", id: renewed.id });
          else back();
        }}
      />
    ),
    back,
  };
}

function linkPlace(link: ShareLink, { sharing, data, go }: Around): Place {
  const back = () => go({ at: "links" });
  return {
    title: shareLinkTitle(link),
    content: (
      <LinkView
        key={link.id}
        link={link}
        data={data}
        onPut={(now) => {
          sharing.put(now);
          // A newer change may already have been read while this reply was on its way.
          sharing.reload();
        }}
        onPerson={(key) => go({ at: "person", key, link: link.id })}
        onGone={() => {
          sharing.dropLink(link.id);
          sharing.reload();
          back();
        }}
      />
    ),
    back,
  };
}

function newLinkPlace({ what, sharing, data, go, onClose }: Around): Place {
  const made = (link: ShareLink) => {
    go({ at: "link", id: link.id });
  };
  return {
    title: S.shareOriginal.newLink,
    content: <NewLink what={what} data={data} onLook={onClose} onPut={sharing.put} onMade={made} />,
    back: () => go({ at: "links" }),
  };
}

function linksPlace({ data, go }: Around): Place {
  return {
    title: S.shareOriginal.links,
    content: <LinksView data={data} onOpen={(id) => go({ at: "link", id })} onNew={() => go({ at: "new-link" })} />,
    back: () => go({ at: "who" }),
  };
}

function whoPlace({ what, data, copies, go, onGive, onPages, onCopies }: Around): Place {
  const opens = {
    person: (key: string) => go({ at: "person", key }),
    links: () => go({ at: "links" }),
    pages: onPages,
    copies: onCopies,
  };
  return { title: S.shareOriginal.who, content: <WhoView data={data} what={what} copies={copies} opens={opens} />, back: onGive };
}
