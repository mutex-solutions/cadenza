import { useState, useSyncExternalStore } from "react";
import { writingOn } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { subscribeAnswers, useAnswers } from "./cards/answers.ts";

/** The question being answered in the page: focus is in its card's form, or its card's dialog is open. */
function answering(): string | undefined {
  const at = document.activeElement?.closest(".cz-cards form") ?? document.querySelector(".cz-cards [role='dialog']");
  return at?.closest("section[id]")?.id.replace(/^(ask|answered)-/, "");
}

/**
 * Which version is on screen: the one picked, else the latest. While someone writes on a version, or has a dialog open
 * over it, a new one doesn't take its place; it does once the words are sent or gone.
 */
export function useShownPost(view: ThreadView | undefined, dialogOpen: boolean) {
  const answers = useAnswers();
  const [picked, pick] = useState<string>();
  const [following, setFollowing] = useState<string>();
  const posts = view?.posts ?? [];
  const latest = posts[posts.length - 1]?.id;
  const has = (id?: string) => posts.some((p) => p.id === id);
  const words = useSyncExternalStore(subscribeAnswers, () => !!view && !!following && writingOn(view, following, answers.read));
  // A question about no version moves along with the latest one.
  const atForm = () => {
    const id = answering();
    return !!id && !!view?.questions.some((q) => q.id === id && q.post_id === following);
  };
  const held = following !== latest && has(following) && (words || dialogOpen || atForm());
  if (following !== latest && !held) setFollowing(latest);
  const id = has(picked) ? picked : (following ?? latest);
  return { round: posts.findIndex((p) => p.id === id), pick };
}
