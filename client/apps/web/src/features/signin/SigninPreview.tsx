/** Admin → Sign-in → Preview the sign-in page: the page as signed-out people see it, with nothing on it to press. */
import { SigninPage } from "./SigninPage.tsx";

export function SigninPreview() {
  return (
    <>
      <p className="signin-nudge" role="note">
        <span>Preview: this is the page people see when they sign in. Nothing on it can be pressed here.</span>
      </p>
      <div inert>
        <SigninPage onDone={() => {}} />
      </div>
    </>
  );
}
