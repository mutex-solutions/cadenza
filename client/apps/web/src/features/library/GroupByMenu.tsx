import { GROUP_OPTIONS, type GroupBy, type Grouping } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Icon, Menu, MenuItem } from "@cadenza/ui-web";
import { groupByPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";

/** Group by ▾: Date, Client or Author, kept on this device. */
export function GroupByMenu({ groupBy, compact }: { groupBy: GroupBy; compact: boolean }) {
  const { library } = useServices();
  const name = GROUP_OPTIONS.find((g) => g.id === groupBy)?.label ?? "";
  const pick = (g: Grouping) => {
    groupByPref.set(g);
    library.setGroupBy(g);
  };
  return (
    <Menu
      label={`${S.library.groupBy}: ${name}`}
      title={S.library.groupBy}
      buttonClass={`grp-btn${groupBy !== "date" ? " on" : ""}`}
      button={
        <>
          <Icon name="lines" />
          {!compact && <span>{name}</span>}
        </>
      }
    >
      {(close) => (
        <>
          <div className="lbl">{S.library.groupBy}</div>
          {GROUP_OPTIONS.map((g, i) => (
            <MenuItem key={g.id} checked={groupBy === g.id} hint={g.hint} hotkey={String(i + 1)} onSelect={() => (pick(g.id), close())}>
              {g.label}
            </MenuItem>
          ))}
        </>
      )}
    </Menu>
  );
}
