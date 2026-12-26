/** One more link to the artifact itself, from the list of links: chosen here, made and copied with one press. */
import { useState } from "react";
import { SHARE_START, type LinkMaker, type ShareChoices } from "@cadenza/app-state";
import type { ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { SeenAs } from "../names/SeenAs";
import { useNameLine } from "../names/useNameLine";
import { FirstShareCard, type BeforeFirst } from "./FirstShareCard";
import { ShareChoicesForm } from "./ShareChoicesForm";
import { useSay } from "./said";
import { useAct } from "./useAct";
import { useBeginCopy } from "./useCopyLink";

export function NewShareLink(props: {
  before: BeforeFirst;
  kind?: string;
  onLook: () => void;
  id: string;
  maker: LinkMaker;
  onMade: (link: ShareLink) => void;
  onChanged: () => void;
}) {
  const { isFirst, first } = props.before;
  const { client } = useApp();
  const say = useSay();
  const beginCopy = useBeginCopy();
  const line = useNameLine(client);
  const act = useAct(props.onChanged, props.onChanged);
  const [choices, setChoices] = useState<ShareChoices>(SHARE_START);
  const make = () =>
    act.run(async () => {
      const copyLink = beginCopy();
      const got = await line?.go((as) => props.maker.make(props.id, choices, as.as));
      if (!got) return;
      props.onMade(got.out);
      if (got.out.address) await copyLink(got.out.address).catch(() => say("Link made. Press Copy to try again."));
    });
  return (
    <>
      {isFirst && <FirstShareCard first={first} kind={props.kind} onLook={props.onLook} />}
      <ShareChoicesForm value={choices} onChange={setChoices} />
      <SeenAs line={line} where="send" busy={act.busy} />
      {act.error ? (
        <Note tone="error" testID="link-error">
          {act.error}
        </Note>
      ) : null}
      <Button
        disabled={isFirst && !first}
        title={S.shareOriginal.makeLink}
        kind="primary"
        busy={act.busy}
        onPress={() => void make()}
        testID="link-make"
      />
    </>
  );
}
