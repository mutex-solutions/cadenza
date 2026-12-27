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
  surelyOut,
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
  /** Your access level: whether a removed session still reads the artifact through it. Undefined when it is not known. */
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
  // The permission last removed. Undo and what that session still can are in the sheet: a toast sits behind it.
  const [last, setRemoved] = useState<{ grant: Grant; name: string }>();
  const { access: a, names } = props;

  /** What a removed session can still do another way, by the access as it is now. Without the level, only what is sure. */
  function stillCan(g: Grant | undefined): string | undefined {
    if (g?.scope !== "session") return undefined;
    return stillEditsLine(g.subject_id, a) ?? stillReadsLine(g.subject_id, a, props.level ?? 0, names);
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
    setRemoved({ grant: g, name });
    // A computer's sessions may have permissions of their own.
    const out = g.scope === "session" && !stillEditsLine(g.subject_id, now) && surelyOut(g.subject_id, now, props.level, names);
    toast(out ? `${name} can't read this now` : `${name} removed`, () => void give(g, name));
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
  const removed = a.grants.some((g) => g.scope === last?.grant.scope && g.subject_id === last.grant.subject_id) ? undefined : last;
  const still = stillCan(removed?.grant);
  const switches = a.grants.some((g) => canSwitchEditing(g, props.artifact));
  const following = useFollowing(switches ? a.artifact_id : undefined);
  const note = [styles.note, { color: colors.muted }];
  return (
    <>
      <SectionLabel inSheet>Also allowed</SectionLabel>
      <CellGroup testID="also-allowed">
        {maker ? <Cell icon="key" title={maker.who} sub={maker.what} testID="access-maker" /> : null}
        {a.grants.map((g) => {
          const name = grantLabel(g, names);
          const where = g.scope === "machine" ? "Any session on that CLI" : "This session";
          return [
            <Cell
              key={g.id}
              icon={g.scope === "machine" ? "server" : "key"}
              title={name}
              // A server before 0.3.5 doesn't know editing, so there is nothing to tell apart.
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
        {a.grants.length || maker || bySetting.length ? null : <Cell title="No one yet" />}
        <Cell icon="plus" tone="add" title="Give access" onPress={() => setGiving((v) => !v)} testID="give-access" />
      </CellGroup>
      {removed ? (
        <CellGroup testID="removed">
          <Cell
            title={`${removed.name} removed`}
            right={
              <LinkButton
                label="Undo"
                accessibilityLabel={`Undo, give ${removed.name} access again`}
                onPress={() => void give(removed.grant, removed.name)}
              />
            }
          />
        </CellGroup>
      ) : null}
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
        Access covers future versions too. Removing it stops new reads through it right away; copies an agent already downloaded stay on its
        computer.
      </Text>
      {/* Last: there can be many, and none of them is changed here. */}
      {bySetting.length ? (
        <CellGroup testID="by-setting">
          {bySetting.map((e) => (
            <Cell key={e.session_id} icon="key" title={e.who} sub={e.what} testID="access-by-setting" />
          ))}
        </CellGroup>
      ) : null}
    </>
  );
}

const styles = StyleSheet.create({
  note: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
