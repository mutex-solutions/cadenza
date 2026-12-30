import { sourceWords, signedOutOf, type SourceLibrary } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Button } from "../../ui/Button";
import { EmptyState } from "./EmptyState";

/** The library when you are signed out of every source: says so, and offers Sign in to each. */
export function SignedOut(props: { sources: SourceLibrary["source"][]; onSignIn: (sourceId: string) => void }) {
  const one = props.sources.length === 1 ? props.sources[0] : undefined;
  return (
    <EmptyState
      testID="library-signed-out"
      title={one ? signedOutOf(one.name) : S.libraryLater.signedOutOfAll}
      body={S.libraryLater.signedOutHint}
    >
      {props.sources.map((s) => (
        <Button
          key={s.id}
          testID={`signed-out-${s.id}`}
          title={one ? S.account.signIn : S.onboarding.signInTo(sourceWords(props.sources, s))}
          accessibilityLabel={S.onboarding.signInTo(sourceWords(props.sources, s))}
          kind={one ? "primary" : "secondary"}
          onPress={() => props.onSignIn(s.id)}
        />
      ))}
    </EmptyState>
  );
}
