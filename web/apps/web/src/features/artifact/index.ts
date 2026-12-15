// The artifact feature, as the app shell sees it: its screens, the upload
// host to mount once, and ways to start an upload or a canvas.
export { artifactScreen } from "./routes.tsx";
export { NEW_CANVAS_PATH, artifactPath, editPath, matchArtifact } from "./paths.ts";
export { UploadHost } from "./upload/UploadHost.tsx";
export { chooseFilesToUpload, requestUpload } from "./upload/uploadRequests.ts";
export { AddMenu } from "./AddMenu.tsx";
