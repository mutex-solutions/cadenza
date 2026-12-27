import { useState } from "react";
import { computerName, pairingWords, type Computer } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Button, Dialog, ErrorText, TextField } from "@cadenza/ui-web";
import "./PairHelper.css";

/** The words of one computer, to compare with its own screen, and the name the person gives it. */
export function PairHelper(props: {
  computer: Computer;
  words: string[];
  busy: boolean;
  error: unknown;
  onSame: (name: string, oneLogin: boolean) => void;
  onClose: () => void;
}) {
  const { computer: c, words, busy } = props;
  const [name, setName] = useState(c.name);
  const [oneLogin, setOneLogin] = useState(false);
  const allow = c.row.state === "blocked" ? agentKeys.allowAgain : agentKeys.allow;
  return (
    <Dialog title={agentKeys.compare} onClose={props.onClose}>
      <form
        className="pair-helper"
        onSubmit={(e) => {
          e.preventDefault();
          if (!busy) props.onSame(name, oneLogin);
        }}
      >
        {c.warn !== "no" && <strong>{(c.warn === "yes" ? agentKeys.admin : agentKeys.unknown).title(c.name)}</strong>}
        <p>{pairingWords.where(c.name)}</p>
        <code>{pairingWords.command}</code>
        <ol className="pair-words">
          {words.map((word, i) => (
            <li key={i}>{word}</li>
          ))}
        </ol>
        <p>{pairingWords.compare}</p>
        {c.pair && <p>{pairingWords.belongs(c.pair.user, c.pair.server)}</p>}
        <TextField label={agentKeys.computer} value={name} onChange={(e) => setName(e.target.value)} maxLength={120} autoComplete="off" />
        <label className="pair-login">
          <input type="checkbox" checked={oneLogin} onChange={(e) => setOneLogin(e.target.checked)} />
          <span>
            {pairingWords.oneLogin}
            <small>{pairingWords.oneLoginHint}</small>
          </span>
        </label>
        <ErrorText error={props.error} />
        <Button type="submit" variant="pri" busy={busy}>
          {allow(computerName(name) || c.name)}
        </Button>
      </form>
    </Dialog>
  );
}
