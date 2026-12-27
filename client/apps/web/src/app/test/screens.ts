// What the app loads later, loaded with the test file instead: on a busy machine reading a screen's modules for the
// first time can take longer than a test may, and it is not what the test asks. Import it where a test renders the app.
import "../../features/accounts/AdminPage.tsx";
import "../../features/artifact/AddMenuItems.tsx";
import "../../features/artifact/ArtifactPage.tsx";
import "../../features/artifact/editor/CanvasEditor.tsx";
import "../../features/artifact/note/EditScreen.tsx";
import "../../features/artifact/note/NotePage.tsx";
import "../../features/names/afterSignUp.tsx";
import "../../features/library/late.ts";
import "../../features/library/LibraryMenuItems.tsx";
import "../../features/settings/LicencesPage.tsx";
import "../../features/settings/SettingsPage.tsx";
import "../../features/sharing/AgentPublishNotice.tsx";
import "../../features/sharing/SharedPage.tsx";
import "../../features/sharing/ShareRequests.tsx";
import "../../features/signin/index.ts";
import "../../features/signin/PasskeyBanner.tsx";
import "../../features/sources/SourceBands.tsx";
import "../../features/sources/SourceList.tsx";
import "../../features/sources/WelcomeDialog.tsx";
import "../background.ts";
import "../forgetAccount.ts";
import "../live.ts";
import "../keepFocus.ts";
import "../shell/CommandBar.tsx";
import "../shell/KeysHelp.tsx";
import "../signedOut.ts";
