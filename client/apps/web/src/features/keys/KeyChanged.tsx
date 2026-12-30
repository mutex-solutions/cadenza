/** The lock of a computer isn't the one this browser keeps: nothing goes to it, and the person has to hear why. */
import { agentKeys } from "@cadenza/strings/agentKeys";

export const KeyChanged = ({ computer }: { computer: string }) => (
  <p role="alert" className="key-changed">
    {agentKeys.veiled.changed(computer)}
  </p>
);
