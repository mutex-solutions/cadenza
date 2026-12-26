/** What is asked before a link changes: its end and name, a new address, or Delete. Whoever came by it stays. */
import { useState } from "react";
import { StyleSheet } from "react-native";
import {
  cameBy,
  deleteShareLink,
  endLine,
  endsAfter,
  newAddressAsk,
  renewShareLink,
  setShareLink,
  shareLinkLine,
  shareLinkTitle,
  staysLine,
} from "@cadenza/app-state";
import type { ArtifactSharing, ShareLink, ShareLinkSetInput } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { Text } from "../../ui/Text";
import { useSay } from "./said";
import { LinkFields, type LinkForm } from "./ShareChoicesForm";
import { useAct } from "./useAct";
import { useBeginCopy } from "./useCopyLink";

const words = S.shareOriginal;

interface LinkStepProps {
  link: ShareLink;
  sharing: ArtifactSharing;
  onPut: (link: ShareLink) => void;
  onChanged: () => void;
  onBack: () => void;
}

const Failed = ({ children }: { children: string }) =>
  children ? (
    <Note tone="error" testID="link-error">
      {children}
    </Note>
  ) : null;

export function ChangeShareLink({ link, onPut, onChanged, onBack }: LinkStepProps) {
  const { client } = useApp();
  const say = useSay();
  const act = useAct(onChanged, onChanged);
  // Read once: the link may be read again while this is open.
  const [had] = useState(link.name ?? "");
  const [form, setForm] = useState<LinkForm>({ name: had });
  const save = async () => {
    const name = form.name.trim();
    const change: ShareLinkSetInput = {
      ...(name !== had ? { name } : {}),
      ...(form.days !== undefined ? { ends_at: endsAfter(form.days) } : {}),
    };
    if (!Object.keys(change).length) return onBack();
    if (!(await act.run(async () => onPut(await setShareLink(client, link.id, change))))) return;
    say(words.saved);
    onBack();
  };
  return (
    <>
      <LinkFields value={form} onChange={setForm} endNow={endLine(link.ends_at)} />
      <Failed>{act.error}</Failed>
      <Button title={words.done} kind="primary" busy={act.busy} onPress={() => void save()} testID="link-save" />
    </>
  );
}

/** kind: what the button does; each is asked first, for the address people have stops working. */
export function AskShareLink({
  kind,
  link,
  sharing,
  onPut,
  onChanged,
  onDone,
  onBack,
}: LinkStepProps & { kind: "address" | "delete"; onDone: () => void }) {
  const { colors } = useTheme();
  const { client } = useApp();
  const say = useSay();
  const beginCopy = useBeginCopy();
  const act = useAct(onChanged, onChanged);
  const stays = staysLine(cameBy(link, sharing.people));
  const go = async () => {
    const copyLink = beginCopy();
    let made: ShareLink | undefined;
    const done = await act.run(async () => {
      if (kind === "delete") return deleteShareLink(client, link.id);
      made = await renewShareLink(client, link.id);
      onPut(made);
    });
    if (!done) return;
    if (made?.address) await copyLink(made.address, words.addressMade);
    else say(words.deleted);
    onDone();
  };
  return (
    <>
      <CellGroup>
        <Cell title={shareLinkTitle(link)} sub={shareLinkLine(link, sharing.people)} testID="link-asked" />
      </CellGroup>
      <Text style={[styles.line, { color: colors.text2 }]}>
        {[kind === "delete" ? words.deleteAsk : newAddressAsk, stays && `${stays} ${words.removeThem}`].filter(Boolean).join(" ")}
      </Text>
      <Failed>{act.error}</Failed>
      <Button
        title={kind === "delete" ? words.deleteLink : words.makeAddress}
        kind={kind === "delete" ? "danger" : "primary"}
        busy={act.busy}
        onPress={() => void go()}
        testID="link-yes"
      />
      <Button title={words.cancel} disabled={act.busy} onPress={onBack} testID="link-no" />
    </>
  );
}

const styles = StyleSheet.create({ line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 } });
