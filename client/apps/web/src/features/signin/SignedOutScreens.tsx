import { useState } from "react";
import type { Output } from "@cadenza/app-transport";
import { AppConsent } from "./AppConsent.tsx";
import { EmailLinkPage } from "./EmailLinkPage.tsx";
import { Login } from "./Login.tsx";
import { OtherAccount } from "./OtherAccount.tsx";
import { OwnerSetup } from "./OwnerSetup.tsx";
import { SigninFailed } from "./SigninFailed.tsx";
import { SigninPage } from "./SigninPage.tsx";

interface SignedOutProps {
  /** The first run, sign-in, or what stands before the app for somebody who is signed in already. */
  screen: "setup" | "login" | "app" | "other" | "failed";
  version?: Output<"version">;
  /** Goes up when the server heard of a sign-out that was owed. */
  back: number;
  dropped: boolean;
  onDone: () => void;
  onSignOut: () => Promise<void>;
  /** Signed in already: on to the app. */
  onStay: () => void;
}

/** Sign-in, or what an emailed link opened: for as long as it shows, as the link takes itself out of the address. */
function AtSignIn({ dropped, ...page }: Pick<SignedOutProps, "onDone" | "back" | "dropped">) {
  const [link] = useState(() => location.pathname === "/signin/email");
  return link && !dropped ? <EmailLinkPage onDone={page.onDone} /> : <SigninPage {...page} dropped={dropped} />;
}

/** The screens before the app. They load together, on use: a signed-in visit never downloads them (bundle budget). */
export function SignedOutScreens({ screen, version, dropped, back, onDone, onSignOut, onStay }: SignedOutProps) {
  switch (screen) {
    case "setup":
      return version?.setup_by_email ? (
        <OwnerSetup legal={version.legal} onDone={onDone} />
      ) : (
        <Login
          setup
          tokenNeeded={version?.setup_token_needed ?? false}
          local={version?.mode === "local"}
          legal={version?.legal}
          onDone={onDone}
        />
      );
    case "app":
      return <AppConsent go={(u) => location.assign(u)} onCancel={onStay} />;
    case "other":
      return <OtherAccount onSignOut={onSignOut} onStay={onStay} />;
    case "failed":
      return <SigninFailed onStay={onStay} />;
    case "login":
      return <AtSignIn dropped={dropped} onDone={onDone} back={back} />;
  }
}
