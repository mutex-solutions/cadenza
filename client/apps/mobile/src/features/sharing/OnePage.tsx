/** One public page: its switch, its address, what holds for it, New address and Unpublish. */
import { useState, type ComponentProps } from "react";
import { StyleSheet } from "react-native";
import {
  copyWaitLine,
  endLine,
  holdsLine,
  endsAfter,
  FINISH_FIRST,
  finishFirst,
  newAddressAsk,
  OLD_HOST,
  pagePlace,
  pageState,
  pageStateLabels,
  pageStateLine,
  pageTitle,
  renewPage,
  setPage,
  shareAgain,
  unpublishWords,
  syncHint,
} from "@cadenza/app-state";
import type { CopySetInput, SentCopy } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { SwitchCell } from "../../ui/SwitchCell";
import { Text } from "../../ui/Text";
import type { GiveProps } from "./give";
import { HostCanError } from "./HostCanError";
import { PageForm, type PageFormValue } from "./PageForm";
import { ShareLink } from "./ShareLink";
import { useSay } from "./said";
import { StateWord } from "./StateWord";
import { useAct } from "./useAct";
import { useHostCan } from "./useHostCan";

type Asking = "change" | "address" | "unpublish";

export function OnePage(
  props: GiveProps & {
    page: SentCopy;
    sheet: Omit<ComponentProps<typeof Sheet>, "title" | "children">;
    /** Opens on Change, from Publish; Done and Back then lead there. */
    changing: boolean;
  },
) {
  const { colors } = useTheme();
  const { client } = useApp();
  const say = useSay();
  const { page, sheet, here, data, onPut, onChanged } = props;
  // A part may be saved, or all of it with the answer lost: it is read again after a failure too.
  const act = useAct(onChanged, onChanged);
  const [asking, setAsking] = useState<Asking | undefined>(props.changing ? "change" : undefined);
  const [form, setForm] = useState<PageFormValue>({ name: page.name ?? "", sync: page.sync === "auto" });
  const place = pagePlace(page, here, data.hosts);
  const title = pageTitle(page, place);
  const last = unpublishWords(place, here);
  const state = pageState(page);
  const stands = !place.disconnected && (state === "active" || state === "off" || state === "ended");
  const host = useHostCan(stands ? page.host_id : undefined);
  const { can } = host;
  const sets = stands && !!can?.setPages;
  const notYet = !!finishFirst(page, data.copies);
  const params = { id: page.id };
  const newest = page.version + page.behind;
  const waits = page.sync === "auto" && copyWaitLine(page).updateNow;
  const close = () => {
    act.forget();
    if (props.changing) sheet.onBack?.();
    else setAsking(undefined);
  };
  const ask = (what: Asking) => () => {
    act.forget();
    setForm({ name: page.name ?? "", sync: page.sync === "auto" });
    setAsking(what);
  };
  const run = async (f: () => Promise<unknown>, said: string) => {
    if (!(await act.run(f))) return;
    say(said);
    close();
  };
  const save = () => {
    const name = form.name.trim();
    const change: CopySetInput = {
      ...(name !== (page.name ?? "") ? { name } : {}),
      ...(form.days !== undefined ? { ends_at: endsAfter(form.days) } : {}),
    };
    const sync = form.sync !== (page.sync === "auto");
    if (!sync && !Object.keys(change).length) return close();
    void run(async () => {
      if (Object.keys(change).length) await setPage(client, page.id, change);
      if (sync) await client.call("copy-sync", { params, body: { sync: form.sync } });
    }, "Saved");
  };
  const steps = {
    change: { title: "Change" },
    address: {
      title: "Make a new address?",
      message: newAddressAsk,
      action: "Make a new address",
      go: () => run(async () => onPut(await renewPage(client, page)), "New address made"),
    },
    unpublish: {
      title: last.title,
      message: last.ask,
      action: last.action,
      go: () =>
        run(async () => {
          await client.call("copy-remove", { params });
          onPut({ ...page, state: "removed" });
        }, last.done),
    },
  };
  const error = act.error ? (
    <Note tone="error" testID="page-error">
      {act.error}
    </Note>
  ) : null;
  const shell = { ...sheet, step: `${sheet.step ?? ""} ${asking ?? ""}`, screen: asking ?? "page", onBack: asking ? close : sheet.onBack };
  if (asking === "change") {
    return (
      <Sheet {...shell} title={steps.change.title}>
        <PageForm
          // A page without an end has Never chosen; that alone changes nothing.
          value={{ ...form, days: form.days ?? (page.ends_at ? undefined : 0) }}
          onChange={(v) => setForm(v.days === 0 && !page.ends_at ? { ...v, days: undefined } : v)}
          canEnd={can?.setPages}
          endNow={endLine(page.ends_at)}
          syncLine={syncHint(
            page,
            page.behind > 0 && form.sync && page.sync !== "auto"
              ? `Updates the page to version ${newest} now, then with every new version.`
              : "New versions go to the page on their own.",
          )}
        />
        <HostCanError of={host} />
        {error}
        <Button title="Done" kind="primary" busy={act.busy} onPress={save} testID="page-save" />
      </Sheet>
    );
  }
  if (asking) {
    const it = steps[asking];
    return (
      <Sheet {...shell} title={it.title}>
        {/* Whole, and scrolling with the rest: two pages can begin alike. */}
        {page.name ? <Text style={[styles.name, { color: colors.text }]}>{page.name}</Text> : null}
        <Text style={[styles.line, { color: colors.text2 }]}>{it.message}</Text>
        {error}
        <Button
          title={it.action}
          kind={asking === "unpublish" && !last.onlyHere ? "danger" : "primary"}
          busy={act.busy}
          onPress={() => void it.go()}
          testID="page-yes"
        />
        <Button title="Cancel" disabled={act.busy} onPress={close} testID="page-no" />
      </Sheet>
    );
  }
  return (
    <Sheet {...shell} title={title}>
      <CellGroup>
        {sets && state !== "ended" ? (
          <SwitchCell
            title={pageStateLabels[state]}
            sub={pageStateLine(page)}
            label="Anybody can open it"
            value={!page.off}
            disabled={act.busy}
            onChange={(on) => void act.run(() => setPage(client, page.id, { on }))}
            testID="page-switch"
          />
        ) : (
          <Cell
            title={place.name}
            sub={place.disconnected && state !== "taken_down" ? `${place.name} is not connected any more.` : pageStateLine(page)}
            right={<StateWord active={state === "active"} label={pageStateLabels[state]} />}
            testID="page-state"
          />
        )}
      </CellGroup>
      {page.link ? <ShareLink link={page.link} label={title} /> : null}
      <CellGroup>
        {stands ? (
          <Cell
            title={endLine(page.ends_at)}
            sub={holdsLine({ sync: page.sync === "auto" })}
            right={<LinkButton label="Change" disabled={act.busy} onPress={ask("change")} testID="page-change" />}
          />
        ) : null}
        <Cell
          title={`Version ${page.version}`}
          sub={page.behind > 0 ? `You are at version ${newest}.` : `On ${place.name}`}
          right={
            stands && (page.behind > 0 || waits) ? (
              <LinkButton
                label="Update"
                disabled={act.busy}
                accessibilityLabel={`Update the page to version ${newest}`}
                onPress={() => void act.run(() => client.call("copy-update", { params }))}
                testID="page-update"
              />
            ) : null
          }
        />
      </CellGroup>
      {can?.setPages === false ? <Note>{OLD_HOST}</Note> : null}
      <HostCanError of={host} />
      {notYet ? <Note>{FINISH_FIRST}</Note> : null}
      <CellGroup>
        {state === "unconfirmed" && !place.disconnected && !notYet ? (
          <Cell
            title="Try again"
            sub="Finishes it. No second page is made."
            disabled={act.busy}
            onPress={() => void act.run(() => shareAgain(client, page))}
            testID="page-again"
          />
        ) : null}
        {sets ? (
          <Cell title="New address" sub="The old one stops." chevron disabled={act.busy} onPress={ask("address")} testID="page-renew" />
        ) : null}
        <Cell
          title={last.action}
          sub={last.line}
          tone={last.onlyHere ? undefined : "danger"}
          chevron
          disabled={act.busy}
          onPress={ask("unpublish")}
          testID="page-unpublish"
        />
      </CellGroup>
      {error}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  line: { fontFamily: MONO, fontSize: 14, lineHeight: 20 },
  name: { fontFamily: MONO, fontSize: 16, lineHeight: 24, fontWeight: "600" },
});
