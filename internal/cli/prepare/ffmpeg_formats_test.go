package prepare

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A list of other files named like a video is not one: what gets converted is
// the file that was named, never one it points to. The usual formats convert
// under any video name.
func TestOnlyTheNamedVideoIsConverted(t *testing.T) {
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("no ffmpeg here")
	}
	dir := t.TempDir()
	clip := func(name string, codec ...string) string {
		t.Helper()
		out := filepath.Join(dir, name)
		args := append([]string{"-v", "error", "-f", "lavfi", "-i", "testsrc=duration=0.2:size=64x64:rate=25"}, codec...)
		if msg, err := exec.CommandContext(t.Context(), bin, append(args, out)...).CombinedOutput(); err != nil { //nolint:gosec // the test names every argument
			t.Skipf("this ffmpeg can't make %s: %s", name, msg)
		}
		return out
	}
	clip("other.ts", "-c:v", "libx264")
	for name, text := range map[string]string{
		"hls.mkv":    "#EXTM3U\n#EXT-X-TARGETDURATION:1\n#EXTINF:0.2,\nother.ts\n#EXT-X-ENDLIST\n",
		"concat.mkv": "ffconcat version 1.0\nfile other.ts\n",
		"dash.mkv": `<?xml version="1.0"?><MPD xmlns="urn:mpeg:dash:schema:mpd:2011" type="static" mediaPresentationDuration="PT0.2S">` +
			`<Period><AdaptationSet mimeType="video/mp2t"><Representation id="1" bandwidth="1"><BaseURL>file://` + dir + `/other.ts</BaseURL>` +
			`<SegmentList duration="1"><SegmentURL media="file://` + dir + `/other.ts"/></SegmentList></Representation></AdaptationSet></Period></MPD>`,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		p, err := File(context.Background(), path, Options{TempDir: t.TempDir(), AllowFFmpeg: true})
		if err == nil {
			t.Errorf("%s: the file it points to was converted: %+v", name, p.File)
		}
	}
	for _, path := range []string{clip("a.webm"), clip("b.avi"), clip("c.mkv", "-c:v", "libx264"), clip("d.mov", "-c:v", "libx264"),
		clip("e.ts", "-c:v", "libx264"), clip("f.flv"), clip("g.mpg"), clip("h.wmv"), clip("i.ogv")} {
		named := strings.TrimSuffix(path, filepath.Ext(path)) + "-named.mkv"
		if err := os.Rename(path, named); err != nil {
			t.Fatal(err)
		}
		p, err := File(context.Background(), named, Options{TempDir: t.TempDir(), AllowFFmpeg: true})
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(path), err)
			continue
		}
		checkRef(t, p)
	}
}
