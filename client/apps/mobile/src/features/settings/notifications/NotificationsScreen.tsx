import { useState } from "react";
import { KIND_SWITCHES, showsChoices, showsNow, withQuietHours } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../../app/shell";
import { TEST_LIMIT_S } from "../../../lib/notifyTest";
import { recentLines } from "../../../lib/recentNotifications";
import { openPhoneSettings } from "../../../native/notifications";
import { PHONE_SYSTEM } from "../../../native/phoneSystem";
import { CellGroup } from "../../../ui/CellGroup";
import { FaultRow } from "../../../ui/FaultRow";
import { SettingSwitch } from "../../../ui/SettingChoice";
import { Gap, SettingLabel, SettingPage } from "../../../ui/SettingPage";
import { SettingRow } from "../../../ui/SettingRow";
import { ValueSwitchRow } from "./ValueSwitchRow";
import { PreviewSheet, QuietSheet, RecentSheet } from "./sheets";
import { TestSlot } from "./TestSlot";
import { TROUBLE } from "./trouble";
import { useNotifications, type Notifications } from "./useNotifications";
import { useTest } from "./useTest";

const words = S.notifications;

/** Settings → Notifications: one page for every server this phone is signed in to. */
export function NotificationsScreen() {
  const { nav, toast } = useShell();
  const n = useNotifications({ align: true });
  const test = useTest();
  const [sheet, setSheet] = useState<"quiet" | "preview" | "recent">();
  const sources = n.sources ?? [];
  const { settings } = n;
  const many = sources.length > 1;
  const openSystem = () => void openPhoneSettings().catch(() => toast(words.cantOpenSettings(PHONE_SYSTEM)));
  const lines = recentLines(
    sources.map((s) => ({ id: s.id, name: s.name, items: s.log, deviceId: s.deviceId })),
    test.tests,
  );
  const close = () => setSheet(undefined);
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  return (
    <>
      <SettingPage title={words.title} onBack={() => nav({ type: "pop" })} testID="notifications">
        {sources.length || n.blocked || n.unavailable ? (
          <>
            <Switches n={n} openSystem={openSystem} />
            <Gap />
          </>
        ) : null}
        {settings ? (
          <>
            <CellGroup>
              <ValueSwitchRow
                title={words.quiet}
                value={`${settings.quiet.start}–${settings.quiet.end}`}
                on={settings.quiet.on}
                disabled={n.busy}
                onChange={(on) => n.change((now) => withQuietHours({ ...now, quiet: settings.quiet }, on, zone))}
                onOpen={() => setSheet("quiet")}
              />
              <SettingRow
                testID="preview"
                title={words.preview}
                value={previewWord(settings)}
                chevron
                onPress={() => setSheet("preview")}
              />
            </CellGroup>
            <SettingLabel>{words.whenAnAgent}</SettingLabel>
            <CellGroup>
              {KIND_SWITCHES.map((k) => (
                <SettingSwitch
                  key={k.key}
                  title={k.what}
                  label={k.label}
                  value={settings[k.key]}
                  disabled={n.busy}
                  onChange={(on) => n.change((now) => ({ ...now, [k.key]: on }))}
                />
              ))}
            </CellGroup>
            <Gap />
          </>
        ) : null}
        <TestSlot n={n} test={test} limit={TEST_LIMIT_S} />
        <Gap />
        <CellGroup>
          {lines.length ? (
            <SettingRow
              testID="recent"
              title={words.recent}
              value={String(lines.length)}
              chevron
              onPress={() => {
                // Notifications keep arriving while the page is open.
                n.reload();
                setSheet("recent");
              }}
            />
          ) : null}
          <SettingRow testID="system-settings" title={words.systemSettings(PHONE_SYSTEM)} out onPress={openSystem} />
        </CellGroup>
      </SettingPage>
      {settings && sheet === "quiet" ? (
        <QuietSheet
          quiet={settings.quiet}
          onClose={close}
          onSave={(times) => n.change((now) => ({ ...now, quiet: { ...settings.quiet, ...times } }))}
        />
      ) : null}
      {settings && sheet === "preview" ? (
        <PreviewSheet
          settings={settings}
          pushes={sources.map((s) => s.push)}
          busy={n.busy}
          onClose={close}
          onChange={(change) => n.change(change)}
        />
      ) : null}
      {sheet === "recent" ? <RecentSheet lines={lines} many={many} onClose={close} /> : null}
    </>
  );
}

const previewWord = (s: NonNullable<Notifications["settings"]>) => {
  const now = showsNow(s);
  return showsChoices(s).find((c) => c.value === now)?.label ?? "";
};

/** Allow notifications, then with several sources each one's own switch, and under each what is wrong with it. */
function Switches({ n, openSystem }: { n: Notifications; openSystem: () => void }) {
  const sources = n.sources ?? [];
  const many = sources.length > 1;
  const stopped = !!n.limit?.blocked;
  const rest = n.busy || !!n.unavailable;
  const single = sources[0];
  const rows = sources.flatMap((s) => {
    const { trouble } = s;
    const fix = trouble && TROUBLE[trouble];
    return [
      many ? (
        <SettingSwitch
          key={s.id}
          testID={`notifications-${s.id}`}
          title={s.name}
          label={`${words.title}, ${s.name}`}
          value={s.on}
          disabled={rest || !n.allowed || stopped}
          onChange={(on) => n.turn(s.id, on)}
        />
      ) : null,
      fix ? (
        <FaultRow
          key={`${s.id}/fault`}
          testID={`fault-${s.id}`}
          who={many ? s.name : undefined}
          words={fix.words}
          fix={fix.fix ? { label: fix.fix, disabled: n.busy, onPress: () => void n.mend(s.id) } : undefined}
        />
      ) : s.mended ? (
        <FaultRow key={`${s.id}/fault`} testID={`fault-${s.id}`} done who={many ? s.name : undefined} words={words.reconnected} />
      ) : null,
    ];
  });
  return (
    <CellGroup>
      {n.unavailable ? (
        <FaultRow testID="fault-app" words={n.unavailable} />
      ) : n.blocked ? (
        <FaultRow testID="fault-system" words={words.blocked(PHONE_SYSTEM)} fix={{ label: words.openSettings, onPress: openSystem }} />
      ) : n.limit && !stopped && n.allowed && sources.some((s) => s.on) ? (
        <FaultRow testID="fault-system" words={words.phoneSilences} fix={{ label: words.openSettings, onPress: openSystem }} />
      ) : null}
      {single ? (
        <SettingSwitch
          testID="allow-notifications"
          title={words.allow}
          // With one source its switch is the phone's.
          value={n.allowed && !stopped && !n.unavailable && (many || single.on)}
          disabled={rest}
          // Blocked for good, only the phone's settings help.
          onChange={(on) => (stopped && !n.limit?.canAsk ? openSystem() : n.allow(on))}
        />
      ) : null}
      {rows}
    </CellGroup>
  );
}
