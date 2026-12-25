/** Who has access to one artifact beyond its rule: its maker, then each permission with Can edit or Can view and Remove. */
import { useState } from "react";
import { StyleSheet } from "react-native";
import {
  canSwitchEditing,
  editWords,
  grantAgain,
  grantLabel,
  grantRole,
  makerRow,
  sessionName,
  settingEditors,
  stillEditsLine,
  stillReadsLine,
  type Names,
} from "@cadenza/app-state";
import type { ArtifactAccess, Grant } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { SheetItem } from "../../ui/SheetItem";
import { Text } from "../../ui/Text";
import { FollowingLines, useFollowing } from "./FollowingLines";

/** What is known of the artifact: uploads and copies from other people can't be edited. */
export interface AccessOf {
  kind?: string;
  origin?: unknown;
}

export function AccessGrants(props: {
  access: ArtifactAccess;
  names: Names;
  /** Your access level: whether a removed session still reads the artifact through it. */
  level: number | undefined;
  artifact: AccessOf;
  /** Loads the access again and answers with it. */
  reload: () => Promise<ArtifactAccess>;
  onError: (text: string) => void;
}) {
  const { colors } = useTheme();
  const { client } = useApp();
  const { toast } = useShell();
  const [giving, setGiving] = useState(false);
  // The session last removed. What it still can is said in the sheet: a toast would sit behind it, and this one matters.
  const [removed, setRemoved] = useState<string>();
  const { access: a, names } = props;

  /** What a removed session can still do another way, by the access as it is now. */
  function stillCan(session: string | undefined, now: ArtifactAccess): string | undefined {
    if (!session) return undefined;
    return stillEditsLine(session, now) ?? (props.level === undefined ? undefined : stillReadsLine(session, now, props.level, names));
  }

  /** Runs one change, then shows the access as it is now. */
  async function change(run: () => Promise<unknown>): Promise<ArtifactAccess | undefined> {
    setRemoved(undefined);
    props.onError("");
    try {
      await run();
      return await props.reload();
    } catch (err) {
      props.onError(errorText(err));
      return undefined;
    }
  }

  async function give(g: Pick<Grant, "scope" | "subject_id"> & { can_edit?: boolean }, name: string) {
    const done = await change(() => client.call("grant-add", { body: grantAgain({ ...g, artifact_id: a.artifact_id }) }));
    if (!done) return;
    setGiving(false);
    toast(`${name} can ${g.can_edit ? "edit" : "read"} this`);
  }

  async function setEditing(g: Grant, name: string, on: boolean) {
    const done = await change(() => client.call("grant-edit", { params: { id: g.id }, body: { can_edit: on } }));
    if (done) toast(`${name} can ${on ? "edit" : "view, not edit,"} this`);
  }

  async function revoke(g: Grant, name: string) {
    const now = await change(() => client.call("grant-remove", { params: { id: g.id } }));
    if (!now) return;
    const session = g.scope === "session" ? g.subject_id : undefined;
    setRemoved(session);
    const line = stillCan(session, now);
    toast(line ? `${name} removed` : `${name} can't read this now`, () => void give(g, name));
  }

  const others = [
    ...names.machines
      .filter((m) => !a.grants.some((g) => g.scope === "machine" && g.subject_id === m.id))
      .map((m) => ({ scope: "machine", id: m.id, name: `All on ${m.name}` })),
    ...names.sessions
      .filter((x) => !a.grants.some((g) => g.scope === "session" && g.subject_id === x.id))
      .map((x) => ({ scope: "session", id: x.id, name: sessionName(names, x.id) })),
  ];
  const maker = makerRow(a);
  const bySetting = settingEditors(a);
  // Worked out each time: another rule can open or close it while the sheet is open.
  const still = stillCan(removed, a);
  const switches = a.grants.some((g) => canSwitchEditing(g, props.artifact));
  const following = useFollowing(switches ? a.artifact_id : undefined);
  const note = [styles.note, { color: colors.muted }];
  return (
    <>
      <SectionLabel inSheet>Also allowed</SectionLabel>
      <CellGroup testID="also-allowed">
        {maker ? <Cell icon="key" title={maker.who} sub={maker.what} testID="access-maker" /> : null}
        {bySetting.map((e) => (
          <Cell key={e.session_id} icon="key" title={e.who} sub={e.what} testID="access-by-setting" />
        ))}
        {a.grants.map((g) => {
          const name = grantLabel(g, names);
          const where = g.scope === "machine" ? "Any session on that CLI" : "This session";
          return [
            <Cell
              key={g.id}
              icon={g.scope === "machine" ? "server" : "key"}
              title={name}
              // A server before 0.3.4 doesn't know editing, so there is nothing to tell apart.
              sub={g.can_edit === undefined ? where : `${grantRole(g)} · ${where}`}
              right={<LinkButton label="Remove" danger accessibilityLabel={`Remove ${name}`} onPress={() => void revoke(g, name)} />}
            />,
            canSwitchEditing(g, props.artifact) ? (
              <SheetItem
                key={`${g.id}/edit`}
                kind="switch"
                label={editWords.canEdit}
                hint={name}
                checked={!!g.can_edit}
                disabled={!g.can_edit && !following}
                onPress={() => void setEditing(g, name, !g.can_edit)}
              />
            ) : null,
          ];
        })}
        {a.grants.length || maker || bySetting.length ? null : <Cell title="Nobody yet" />}
        <Cell icon="plus" tone="add" title="Give access" onPress={() => setGiving((v) => !v)} testID="give-access" />
      </CellGroup>
      {still ? (
        <Note tone="strong" testID="still-reads">
          {still}
        </Note>
      ) : null}
      {giving ? (
        <CellGroup testID="give-list">
          {others.length ? (
            others.map((o) => (
              <SheetItem
                key={`${o.scope}/${o.id}`}
                icon={o.scope === "machine" ? "server" : "key"}
                label={o.name}
                onPress={() => void give({ scope: o.scope, subject_id: o.id }, o.name)}
              />
            ))
          ) : (
            <Cell title="Every CLI and session can already read it" />
          )}
        </CellGroup>
      ) : null}
      {switches ? (
        <>
          <Text style={note}>
            {editWords.canEdit}: {editWords.gives}
          </Text>
          <FollowingLines lines={following} style={note} />
        </>
      ) : null}
      <Text style={note}>
        Access covers future versions too. Removing it stops new reads right away; copies an agent already downloaded stay on its machine.
      </Text>
    </>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
