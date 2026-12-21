import { helpRows } from "@cadenza/keys";
import { S } from "@cadenza/strings";
import { Dialog } from "@cadenza/ui-web";
import { setKeysHelp } from "../help.ts";
import { singleKeysPref } from "../prefs.ts";

/** The `?` list: every key that works, by where it works, from the one key list. */
export function KeysHelp() {
  const single = singleKeysPref.use();
  return (
    <Dialog title={S.keys.title} onClose={() => setKeysHelp(false)} className="helpbox">
      <div className="help-l">
        {helpRows(single).map((g) => (
          <section key={g.group} className="help-g">
            <h3>{g.group}</h3>
            <dl>
              {g.rows.map((r) => (
                <div key={r.label} className="help-r">
                  <dt>
                    {r.keys.map((k) => (
                      <kbd key={k}>{k}</kbd>
                    ))}
                  </dt>
                  <dd>{r.label}</dd>
                </div>
              ))}
            </dl>
          </section>
        ))}
      </div>
      <p className="help-n">{single ? S.keys.singleOn : S.keys.singleOff}</p>
    </Dialog>
  );
}
