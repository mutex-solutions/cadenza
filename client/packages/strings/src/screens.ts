// One file per screen, so that the web app loads the words of a screen with that screen: a bundler that sees
// S.<screen> takes that file only. Never pass S around whole: that would put every word back into the first load.
// The note editor's words are not here: it takes them from @cadenza/strings/noteEditor, and S would bring all the others.
export { app } from "./screens/app.ts";
export { account } from "./screens/account.ts";
export { signin } from "./screens/signin.ts";
export { companySignin } from "./screens/companySignin.ts";
export { library } from "./screens/library.ts";
export { libraryLater } from "./screens/libraryLater.ts";
export { canvas } from "./screens/canvas.ts";
export { noteFiles } from "./screens/noteFiles.ts";
export { privacyPolicy } from "./screens/privacyPolicy.ts";
export { onboarding } from "./screens/onboarding.ts";
export { sources } from "./screens/sources.ts";
export { artifact } from "./screens/artifact.ts";
export { sharing } from "./screens/sharing.ts";
export { shareOriginal } from "./screens/shareOriginal.ts";
export { door } from "./screens/door.ts";
export { settings } from "./screens/settings.ts";
export { phoneSettings } from "./screens/phoneSettings.ts";
export { accountEmail } from "./screens/accountEmail.ts";
export { notifications } from "./screens/notifications.ts";
export { menu } from "./screens/menu.ts";
export { sidebar } from "./screens/sidebar.ts";
export { toast } from "./screens/toast.ts";
export { keys } from "./screens/keys.ts";
export { people } from "./screens/people.ts";
export { member } from "./screens/member.ts";
export { names } from "./screens/names.ts";
export { drawing } from "./screens/drawing.ts";
export { templates } from "./screens/templates.ts";
export { leaving } from "./screens/leaving.ts";
