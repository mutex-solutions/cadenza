import { useCallback, useEffect, useState } from "react";
import {
  ACCESS_LEVELS,
  AGENTS_ARCHIVE,
  AGENTS_EDIT,
  agentsEditChangedMessage,
  agentsEditOf,
  agentsEditTitle,
  grantedArtifacts,
  levelChangedMessage,
  narrowingNote,
  newestOnly,
  settingsEvent,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { RadioGroup, SettingRadio, SettingSwitch } from "../../ui/SettingChoice";
import { Gap, SettingLabel } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { useKeysRow } from "../keys/useKeysRow";
import { useSourceChanges } from "../sources/useSourceChanges";
import { useMutedRequests } from "./useMutedRequests";
import { PermissionsSheet } from "./PermissionsSheet";
import { knowFacts } from "./serverFacts";
import { useLoadError } from "./settingsErrors";

const W = S.phoneSettings;

/** A source's settings → Agent access: what agents read, edit and archive without asking, and what you allowed or muted. */
export function AccessPage() {
  const { client } = useApp();
  const { toast } = useShell();
  const [level, setLevel] = useState<number>();
  // Undefined on a server that doesn't know the choice: then it isn't shown.
  const [agentsEdit, setAgentsEdit] = useState<string>();
  const [archive, setArchive] = useState<boolean>();
  const [grants, setGrants] = useState<number>();
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [error, setError] = useState("");
  const [reviewing, setReviewing] = useState(false);
  const muted = useMutedRequests();
  const keys = useKeysRow();
  const ownError = useLoadError("access", loadError);

  const [ask] = useState(newestOnly);
  const load = useCallback(() => {
    const newest = ask();
    client.call("access").then(
      (a) => {
        if (!newest()) return;
        setLevel(a.level);
        setAgentsEdit(agentsEditOf(a));
        knowFacts(client, { level: a.level });
        setLoadError("");
      },
      (e: unknown) => newest() && setLoadError(errorText(e)),
    );
    const quiet = () => undefined;
    client.call("retention").then((r) => newest() && setArchive(r.agents_archive_others), quiet);
    client.call("grants").then((r) => newest() && setGrants(r.grants.length), quiet);
  }, [client, ask]);
  useEffect(load, [load]);
  useSourceChanges(settingsEvent, load);

  async function act(f: () => Promise<void>) {
    setBusy(true);
    setError("");
    ask(); // a read asked for before this must not bring the old choice back
    try {
      await f();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const pick = (n: number, undo = false) =>
    act(async () => {
      const was = level;
      const picked = await client.call("access-level", { body: { level: n } });
      setLevel(picked.level);
      knowFacts(client, { level: picked.level });
      if (undo || was === undefined) return;
      // Narrowing keeps what you allowed by hand: say how many stay readable.
      const given = n < was ? await client.call("grants").catch(() => null) : null;
      const kept = given && narrowingNote(was, n, grantedArtifacts(given.grants));
      toast([levelChangedMessage(n), kept].filter(Boolean).join(". "), () => void pick(was, true));
    });

  const pickEdit = (value: string, undo = false) =>
    act(async () => {
      const was = agentsEdit;
      setAgentsEdit(agentsEditOf(await client.call("access-agents-edit", { body: { agents_edit: value } })));
      if (!undo && was) toast(agentsEditChangedMessage(value), () => void pickEdit(was, true));
    });

  const letArchive = (on: boolean) =>
    act(async () => {
      setArchive(on);
      try {
        setArchive((await client.call("retention-set", { body: { agents_archive_others: on } })).agents_archive_others);
      } catch (e) {
        setArchive(!on);
        throw e;
      }
    });

  if (level === undefined) return ownError ? <Note tone="error">{ownError}</Note> : null;
  return (
    <>
      <SettingLabel first>{W.readWithoutAsking}</SettingLabel>
      <RadioGroup name={W.readWithoutAsking} testID="access-levels">
        {ACCESS_LEVELS.map((l) => (
          <SettingRadio
            key={l.n}
            title={l.title}
            sub={l.n === 4 ? W.exceptOnlyYou : undefined}
            checked={level === l.n}
            disabled={busy}
            onPick={() => void pick(l.n)}
            testID={`level-${l.n}`}
          />
        ))}
      </RadioGroup>
      {agentsEdit ? (
        <>
          <SettingLabel>{agentsEditTitle}</SettingLabel>
          <RadioGroup name={agentsEditTitle} testID="agents-edit">
            {AGENTS_EDIT.map((c) => (
              <SettingRadio
                key={c.value}
                title={c.title}
                checked={agentsEdit === c.value}
                disabled={busy}
                onPick={() => void pickEdit(c.value)}
                testID={`edit-${c.value}`}
              />
            ))}
          </RadioGroup>
        </>
      ) : null}
      {error ? <Note tone="error">{error}</Note> : null}
      <Gap />
      <CellGroup>
        {archive === undefined ? null : (
          <SettingSwitch
            title={AGENTS_ARCHIVE.label}
            value={archive}
            disabled={busy}
            onChange={(on) => void letArchive(on)}
            testID="agents-archive"
          />
        )}
        {muted}
        <SettingRow
          title={W.permissions}
          value={grants?.toString()}
          chevron
          onPress={() => setReviewing(true)}
          testID="review-permissions"
        />
        {keys}
      </CellGroup>
      <PermissionsSheet
        visible={reviewing}
        onClose={() => {
          setReviewing(false);
          load();
        }}
      />
    </>
  );
}
