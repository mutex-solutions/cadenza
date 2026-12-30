import { useRef, useState } from "react";
import { sourceHint, sourceWords, levelTitle, type Source } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { placeOfSource, placesOf } from "../../lib/newPlace";
import { savePlace } from "../../native/newPlace";
import { notePrefs } from "../../native/notePrefs";
import { CellGroup } from "../../ui/CellGroup";
import { KeepRoom } from "../../ui/KeepRoom";
import { RadioGroup, SettingRadio, SettingSwitch } from "../../ui/SettingChoice";
import { Gap, SettingLabel, SettingPage } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { audience } from "./noteAnswer";
import { useNotes } from "./useNotes";

const W = S.phoneSettings;

/** Settings → New notes: whether they stay on this phone, what agents get of them, and where they and uploads are saved. */
export function NotesPage() {
  const { nav, settingsSync, sources, toast } = useShell();
  const notes = useNotes();
  const [changed, setChanged] = useState<string>();
  /** A chosen source that was signed out when the page opened: it keeps its row until the page is left. */
  const away = useRef<Source>(undefined);
  const list = sources.list ?? [];
  const open = placesOf(sources);
  const place = changed ?? notes.saved;
  const chosen = list.find((s) => placeOfSource(s.id) === place);
  if (chosen && !open.includes(chosen)) away.current = chosen;
  const onPhone = !!notes.onPhone;
  const answer = notes.answer(place);
  // More than one, or one that is signed out: each says its own answer by its name.
  const named = list.length > 1 || open.length < list.length;

  const start = (next: "level" | "owner") => {
    notes.setStart(next);
    void notePrefs.setStart(next).then(() => settingsSync?.syncNow().catch(() => undefined));
  };
  const save = (next: string) => {
    setChanged(next);
    savePlace(next).catch((e: unknown) => {
      setChanged(place);
      toast(errorText(e));
    });
  };
  const access = (s: Source) => {
    if (!open.includes(s))
      return <SettingRow key={s.id} title={s.name} hint={sourceHint(list, s)} value={W.signedOut} testID={`notes-access-${s.id}`} />;
    const level = notes.levelOf(s.id);
    return (
      <SettingRow
        key={s.id}
        title={named ? s.name : W.access}
        hint={sourceHint(list, s)}
        value={level === undefined ? undefined : named && answer === W.varies ? audience(level) : levelTitle(level)}
        chevron
        onPress={() => nav({ type: "push", screen: { name: "source-setting", source: s.id, page: "access" } })}
        testID={`notes-access-${s.id}`}
      />
    );
  };

  return (
    <SettingPage title={W.newNotes} onBack={() => nav({ type: "pop" })} testID="notes-page">
      {notes.ready ? (
        <>
          <CellGroup>
            <SettingSwitch icon="phone" title={W.phoneOnly} value={onPhone} onChange={notes.setOnPhone} testID="notes-on-phone" />
          </CellGroup>
          <SettingLabel>{W.privacy}</SettingLabel>
          <RadioGroup name={W.privacy}>
            <SettingRadio
              icon="me"
              title={W.onlyYou}
              checked={onPhone || notes.start === "owner"}
              disabled={onPhone}
              onPick={() => start("owner")}
              testID="notes-start-owner"
            />
            <SettingRadio
              icon="agents"
              title={answer}
              checked={!onPhone && notes.start === "level"}
              disabled={onPhone}
              onPick={() => start("level")}
              testID="notes-start-level"
            />
          </RadioGroup>
          {list.length ? (
            <>
              {named ? <SettingLabel>{W.access}</SettingLabel> : <Gap />}
              <CellGroup>{list.map(access)}</CellGroup>
              <KeepRoom
                ghosts={[W.saveTo, W.saveUploadsTo].map((t) => (
                  <SettingLabel key={t}>{t}</SettingLabel>
                ))}
              >
                <SettingLabel>{onPhone ? W.saveUploadsTo : W.saveTo}</SettingLabel>
              </KeepRoom>
              <RadioGroup name={onPhone ? W.saveUploadsTo : W.saveTo}>
                <SettingRadio title={W.ask} checked={!chosen} onPick={() => save("")} testID="new-place-ask" />
                {list
                  .filter((s) => open.includes(s) || s === away.current)
                  .map((s) =>
                    open.includes(s) ? (
                      <SettingRadio
                        key={s.id}
                        title={s.name}
                        sub={sourceHint(list, s)}
                        checked={s === chosen}
                        onPick={() => save(placeOfSource(s.id))}
                        testID={`new-place-${s.id}`}
                      />
                    ) : (
                      <SettingRadio
                        key={s.id}
                        title={s.name}
                        sub={[sourceHint(list, s), W.signedOut, W.ask].filter(Boolean).join(" · ")}
                        label={[sourceWords(list, s), W.signedOut, W.ask].join(". ")}
                        checked={s === chosen}
                        disabled={s !== chosen}
                        onPick={() => undefined}
                        testID={`new-place-${s.id}`}
                      />
                    ),
                  )}
              </RadioGroup>
            </>
          ) : null}
        </>
      ) : null}
    </SettingPage>
  );
}
