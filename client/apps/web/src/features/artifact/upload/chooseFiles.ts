import { requestUpload } from "./uploadRequests.ts";

/** Opens the file picker (or, with camera, the phone's camera); the chosen files go to the upload dialog. */
export function chooseFilesToUpload(camera = false): void {
  const input = document.createElement("input");
  input.type = "file";
  input.multiple = !camera;
  if (camera) {
    input.accept = "image/*,video/*";
    input.setAttribute("capture", "environment");
  }
  input.addEventListener("change", () => requestUpload(input.files ? [...input.files] : []));
  input.click();
}
