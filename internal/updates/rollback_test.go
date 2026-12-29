package updates

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Going back signs an earlier update again, so it takes only one that this
// key signed, as it is, for this place.
func TestRollbackTakesOnlyAnUpdateItSigned(t *testing.T) {
	ctx := context.Background()
	store := newMemStore()
	pub := newTestPublisher(t, store, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	publish := func(runtime, platform string) (string, Signed) {
		t.Helper()
		out, err := pub.Publish(ctx, PublishInput{Dist: writeExport(t), Runtime: runtime, Platforms: []string{platform}})
		if err != nil {
			t.Fatal(err)
		}
		doc, _ := readManifestDoc(t, store, runtime, platform, out[0].UpdateID)
		return out[0].UpdateID, doc
	}
	id, good := publish("1.0.0", "android")
	_, another := publish("1.0.0", "android")
	iosID, ios := publish("1.0.0", "ios")
	laterID, later := publish("2.0.0", "android")
	changed := good
	changed.Body = strings.Replace(good.Body, testURL, "https://elsewhere.example.com", 1)
	unsigned, otherKeyID := good, good
	unsigned.Signature = ""
	otherKeyID.Signature = strings.Replace(good.Signature, `keyid="main"`, `keyid="other"`, 1)

	for name, c := range map[string]struct {
		id  string
		doc Signed
	}{
		"a changed body":                   {id, changed},
		"no signature":                     {id, unsigned},
		"another key's name":               {id, otherKeyID},
		"another update under this id":     {id, another},
		"an update of the other platform":  {iosID, ios},
		"an update of a different runtime": {laterID, later},
	} {
		if err := writeJSON(ctx, store, updateKey("1.0.0", "android", c.id), c.doc); err != nil {
			t.Fatal(err)
		}
		store.puts = nil
		if _, err := pub.Rollback(ctx, RollbackInput{Runtime: "1.0.0", Platforms: []string{"android"}, ToID: c.id}); err == nil || len(store.puts) != 0 {
			t.Errorf("%s: err %v, wrote %v", name, err, store.puts)
		}
	}
	if err := writeJSON(ctx, store, updateKey("1.0.0", "android", id), good); err != nil {
		t.Fatal(err)
	}
	back := id
	for range 2 { // also to an update that itself came from going back
		out, err := pub.Rollback(ctx, RollbackInput{Runtime: "1.0.0", Platforms: []string{"android"}, ToID: back})
		if err != nil {
			t.Fatal(err)
		}
		back = out[0].UpdateID
	}
	var m Manifest
	doc, _ := readManifestDoc(t, store, "1.0.0", "android", back)
	if err := json.Unmarshal([]byte(doc.Body), &m); err != nil || !strings.HasPrefix(m.LaunchAsset.URL, testURL) {
		t.Fatalf("went back to %+v, %v", m, err)
	}
}
