import { useCallback, useEffect, useState } from "react";
import { settingsEvent } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { CellGroup } from "../../ui/CellGroup";
import { FaultRow } from "../../ui/FaultRow";
import { Note } from "../../ui/Note";
import { SettingLabel } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { AskSheet, ThingSheet } from "../../ui/SettingSheet";
import { useSourceChanges } from "../sources/useSourceChanges";
import { ApproveDeviceSheet } from "./ApproveDeviceSheet";
import { readDevices, thingAge, type Thing } from "./devices";
import { PairSheet } from "./PairSheet";
import { PendingDevices, usePending } from "./PendingDevices";
import { knowFacts } from "./serverFacts";
import { useSectionData } from "./useSectionData";

const W = S.phoneSettings;

/** A source's settings → Devices: this phone and the others, the CLIs and their agents' sessions, who gets notifications, and adding one. */
export function DevicesPage() {
  const { client, trustedDeviceId, devices: registration } = useApp();
  const read = useCallback(
    async () => readDevices(client, trustedDeviceId, (await registration.get().catch(() => null))?.deviceId),
    [client, trustedDeviceId, registration],
  );
  const { data, busy, error, setError, act, reload } = useSectionData("devices", read, "device.signed_in", "device.changed");
  useSourceChanges(settingsEvent, () => void reload());
  const [openId, setOpenId] = useState<string>();
  const [doing, setDoing] = useState<"approve" | "pair" | "others">();
  const requests = usePending(!!data?.local);
  useEffect(() => {
    if (data) knowFacts(client, { devices: (data.here ? 1 : 0) + data.others.length + data.clis.length });
  }, [client, data]);
  if (!data) return null;
  const open = [...data.others, ...data.clis, ...data.sessions, ...data.notified].find((t) => t.id === openId && !t.endRefused);
  const row = (t: Thing) => (
    <SettingRow
      key={t.id}
      title={t.name}
      value={t.failed ? S.notifications.sendFailed : thingAge(t)}
      bad={t.failed}
      chevron={!t.endRefused}
      onPress={
        t.endRefused
          ? undefined
          : () => {
              setError("");
              setOpenId(t.id);
            }
      }
      testID={`device-${t.id}`}
    />
  );
  const close = () => setDoing(undefined);
  // Why some can't be ended stands once, under the first list with one.
  const refusedIn = [data.others, data.clis, data.sessions].find((list) => list.some((t) => t.endRefused));
  const onlyOwn = (list: Thing[]) =>
    list === refusedIn ? <Note testID="only-own">{data.local ? S.settings.removesOnlyOwn : S.settings.signsOutOnlyOwn}</Note> : null;
  return (
    <>
      <SettingLabel first>{W.phonesAndBrowsers}</SettingLabel>
      <CellGroup testID="devices">
        {requests.pending.map((p) => (
          <FaultRow
            key={p.id}
            head={p.name}
            words={W.waits}
            fix={{ label: W.check, onPress: () => setDoing("approve") }}
            testID={`waits-${p.id}`}
          />
        ))}
        {data.here ? (
          <SettingRow title={data.here} value={data.here === W.thisPhone ? undefined : W.thisPhone} testID="this-phone" />
        ) : null}
        {data.others.map(row)}
        <SettingRow title={W.approveDevice} tone="add" onPress={() => setDoing("approve")} testID="approve-device" />
        {data.endOthers ? (
          <SettingRow
            title={W.signOutOthers}
            tone="danger"
            disabled={busy}
            onPress={() => {
              setError("");
              setDoing("others");
            }}
            testID="sign-out-others"
          />
        ) : null}
      </CellGroup>
      {onlyOwn(data.others)}
      <SettingLabel>{W.clis}</SettingLabel>
      <CellGroup testID="machines">
        {data.clis.map(row)}
        <SettingRow title={W.pairCli} tone="add" onPress={() => setDoing("pair")} testID="pair-machine" />
      </CellGroup>
      {onlyOwn(data.clis)}
      {data.sessions.length ? (
        <>
          <SettingLabel>{W.sessions}</SettingLabel>
          <CellGroup testID="sessions">{data.sessions.map(row)}</CellGroup>
          {onlyOwn(data.sessions)}
        </>
      ) : null}
      {data.notifiesHere || data.notified.length ? (
        <>
          <SettingLabel>{W.notifications}</SettingLabel>
          <CellGroup testID="notified">
            {data.notifiesHere ? (
              <SettingRow
                title={data.here ?? W.thisPhone}
                value={data.notifiesHere.failed ? S.notifications.sendFailed : data.here && W.thisPhone}
                bad={data.notifiesHere.failed}
                testID="notified-here"
              />
            ) : null}
            {data.notified.map(row)}
          </CellGroup>
        </>
      ) : null}
      {error && !open && doing !== "others" ? <Note tone="error">{error}</Note> : null}
      <ThingSheet
        name={open?.name}
        ask={open?.ask ?? ""}
        verb={open?.verb ?? ""}
        busy={busy}
        error={error}
        onYes={() => open && void act(open.end, open.done)}
        onClose={() => setOpenId(undefined)}
      >
        {open && thingAge(open) ? (
          <CellGroup>
            <SettingRow title={open.fact} value={thingAge(open, true)} testID="device-when" />
            {open.code ? <SettingRow title={W.session} value={open.code} testID="device-code" /> : null}
          </CellGroup>
        ) : null}
      </ThingSheet>
      <AskSheet
        visible={doing === "others"}
        title={`${W.signOutOthers}?`}
        yes={W.signOut}
        no={W.stay}
        busy={busy}
        error={error}
        onYes={() =>
          void act(async () => {
            await client.call("signin-devices-end-others");
            close();
          }, "Signed out everywhere else")
        }
        onNo={close}
      />
      {data.local ? (
        <PendingDevices requests={requests} visible={doing === "approve"} onClose={close} onChanged={() => void reload()} />
      ) : (
        <ApproveDeviceSheet
          visible={doing === "approve"}
          onClose={close}
          onDone={(message) => {
            close();
            void act(async () => undefined, message);
          }}
        />
      )}
      <PairSheet visible={doing === "pair"} onClose={close} onPaired={() => void reload()} />
    </>
  );
}
