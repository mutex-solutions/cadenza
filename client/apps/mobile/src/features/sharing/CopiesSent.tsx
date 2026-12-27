/** The copies people have, each with what you can do to it. */
import { personCopies, personCopy } from "@cadenza/app-state";
import { Note } from "../../ui/Note";
import { CopyActions } from "./CopyActions";
import type { GiveProps } from "./give";
import { ShareDest } from "./ShareDest";

export function CopiesSent({ data, here, onChanged }: Pick<GiveProps, "data" | "here" | "onChanged">) {
  const copies = personCopies(data.copies);
  if (!copies.length) return <Note>No copies sent.</Note>;
  return copies.map((c) => {
    const words = personCopy(c, here, data.hosts);
    return (
      <ShareDest
        key={c.id}
        icon={c.audience === "link" ? "link" : "users"}
        title={words.title}
        line={words.status}
        testID={`share-person-${c.id}`}
      >
        <CopyActions copy={c} words={words} onChanged={onChanged} />
      </ShareDest>
    );
  });
}
