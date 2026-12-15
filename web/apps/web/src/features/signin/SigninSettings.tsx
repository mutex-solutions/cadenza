import { DevicesPanel } from "./DevicesPanel.tsx";
import { PasskeysPanel } from "./PasskeysPanel.tsx";
import { SigninMethodsPanel } from "./SigninMethodsPanel.tsx";

/** Everything about signing in on the Settings page. */
export function SigninSettings() {
  return (
    <>
      <SigninMethodsPanel />
      <PasskeysPanel />
      <DevicesPanel />
    </>
  );
}
