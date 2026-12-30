import { isOriginal, noAnswerText } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import type { Services } from "../../app/services.tsx";
import { focusBack } from "./rowEl.ts";

/** Stars or unstars with a message and Undo; says so when the server refuses. */
export function starRow({ library, toaster }: Services, item: LibraryItem): void {
  if ((item.author === "shared" && !isOriginal(item)) || item.shared_url) return;
  const on = !item.starred;
  const run = (v: boolean) => library.setStar(item.id, v).catch((e: unknown) => toaster.show(noAnswerText(e) ?? S.toast.starFailed));
  void run(on);
  toaster.show(on ? S.toast.starred : S.toast.unstarred, () => {
    void run(!on);
    focusBack(document.querySelector(".lib-main"), item.id);
  });
}
