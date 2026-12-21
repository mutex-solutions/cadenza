/** The address of a source to connect, with Get a code. */
import { useState } from "react";
import { Button } from "../../ui/Button";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";

export function ConnectAddress({ busy, error, onStart }: { busy: boolean; error: string; onStart: (url: string) => void }) {
  const [url, setUrl] = useState("");
  return (
    <>
      <Field
        label="Address"
        value={url}
        onChangeText={setUrl}
        placeholder="https://cadenza.example.com"
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        testID="host-url"
      />
      {error ? <Note tone="error">{error}</Note> : null}
      <Button title="Get a code" kind="primary" busy={busy} disabled={!url.trim()} onPress={() => onStart(url.trim())} testID="host-add" />
    </>
  );
}
