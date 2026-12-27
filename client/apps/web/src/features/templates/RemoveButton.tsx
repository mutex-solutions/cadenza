// The one sign that takes something out of a form: a row, a column, a file.
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";

export function RemoveButton({ what, press }: { what: string; press: () => void }) {
  return (
    <button type="button" className="link remove" aria-label={`${S.templates.remove} ${what}`} onClick={press}>
      <Icon name="close" size={16} />
    </button>
  );
}
