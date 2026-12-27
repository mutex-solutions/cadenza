import { accessSign } from "@cadenza/app-state";
import { Icon } from "@cadenza/ui-web";

/** The sign beside the words that say which agents read something: a person, or a person with an agent. */
export function AccessSign({ words, size }: { words: string; size: number }) {
  const { icon, name } = accessSign(words);
  const sign = <Icon name={icon} size={size} />;
  return name ? (
    <span role="img" aria-label={name} className="access-sign">
      {sign}
    </span>
  ) : (
    sign
  );
}
