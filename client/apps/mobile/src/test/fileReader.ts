/** React Native's FileReader, as far as the app uses it. Node has none. */
export class FakeFileReader {
  result = "";
  onload = () => undefined as void;
  readAsDataURL(blob: Blob) {
    void blob.arrayBuffer().then((b) => {
      this.result = `data:application/octet-stream;base64,${btoa(String.fromCharCode(...new Uint8Array(b)))}`;
      this.onload();
    });
  }
}
