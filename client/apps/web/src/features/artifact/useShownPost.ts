import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { writingOn, type Membership } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { subscribeAnswers, useAnswers } from "./cards/answers.ts";
import { keepHere, readHere } from "./here.ts";

/** The question being answered in the page: focus is in its card's form, or its card's dialog is open. */
function answering(): string | undefined {
  const at = document.activeElement?.closest(".cz-ask form") ?? document.querySelector(".cz-cards [role='dialog']");
  return at?.closest("section[id]")?.id.replace(/^(ask|answered)-/, "");
}

/** Whether a version still has questions to answer. A review is closed by the next version, so it holds nobody. */
function asksOn(view: ThreadView | undefined, postId: string | undefined): boolean {
  return !!postId && !!view?.questions.some((q) => q.status === "open" && !q.review && q.post_id === postId);
}

/**
 * Which version is on screen: the one picked, else the latest. While someone writes on a version, or has a dialog open
 * over it, a new one doesn't take its place; it does once the words are sent or gone. A version with open questions
 * stays until you ask for the new one: newer is then the version that is waiting, also when it arrived while you read a
 * version you picked. A version only seen in the saved copy
 * doesn't: what the server has by now shows first.
 */
export function useShownPost(view: ThreadView | undefined, dialogOpen: boolean, saved = false, owner?: Membership["owner"]) {
  const answers = useAnswers();
  // The version picked, and which was the latest then.
  const [picked, setPicked] = useState(readHere);
  const [following, setFollowing] = useState<string>();
  const [stayed, setStayed] = useState<string>();
  const [live, setLive] = useState(false);
  const posts = view?.posts ?? [];
  const latest = posts[posts.length - 1]?.id;
  const has = (id?: string) => posts.some((p) => p.id === id);
  const behind = following !== latest && has(following);
  const words = useSyncExternalStore(
    subscribeAnswers,
    () => behind && !!view && !!following && writingOn(view, following, answers.read, owner),
  );
  // A question about no version moves along with the latest one.
  const atForm = () => {
    const id = answering();
    return !!id && !!view?.questions.some((q) => q.id === id && q.post_id === following);
  };
  const stays = behind && (stayed === following || (live && asksOn(view, following)));
  if (stays && stayed !== following) setStayed(following);
  const held = stays || (behind && (words || dialogOpen || atForm()));
  if (following !== latest && !held) setFollowing(latest);
  if (view && !saved && !live) setLive(true);
  const id = has(picked.post) ? picked.post : (following ?? latest);
  // Picking the latest is following it.
  if (picked.post && picked.post === latest && !saved) {
    setPicked({});
    setStayed(undefined);
    setFollowing(latest);
  }
  const news = id === picked.post && id !== latest && (asksOn(view, id) || (!!picked.latest && picked.latest !== latest));
  useEffect(() => {
    const { post } = readHere();
    if (id && post && post !== id) keepHere({});
  }, [id]);
  const pick = useCallback(
    (post: string | undefined) => {
      keepHere({ post, latest });
      setPicked({ post, latest });
    },
    [latest],
  );
  return {
    round: posts.findIndex((p) => p.id === id),
    pick,
    newer: news || ((stays || (behind && words)) && id === following) ? latest : undefined,
    showNewer: () => {
      keepHere({});
      setPicked({});
      setStayed(undefined);
      setFollowing(latest);
    },
  };
}
