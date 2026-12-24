package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// What you add from a phone is in the library under that phone, by the name
// Clients shows, whichever client reads the library.
func TestUploadsAndCanvasesNameTheirClient(t *testing.T) {
	h := newHarness(t)
	_, owner := h.Public(t)
	req := h.askDevice(t, "Pixel 9", phoneInstall, "phone")
	h.mustCall(t, "POST", "/api/v1/trusted-devices/approve", owner, spec.DeviceCodeInput{Code: req.Code}, nil)
	poll, _ := h.pollDevice(t, req)
	phone := poll.Token

	pdf := media.FileRef{SHA256: sha("plan"), Size: 4, Type: media.TypePDF, Name: "plan.pdf"}
	h.upload(t, phone, pdf, []byte("plan"))
	var up, canvas spec.PublishOutput
	h.mustCall(t, "POST", "/api/v1/artifacts/uploads", phone, spec.UploadArtifactInput{Files: []media.FileRef{pdf}}, &up)
	var d spec.DraftOutput
	h.mustCall(t, "POST", "/api/v1/drafts", phone, spec.DraftInput{Title: "Copy rules", Body: "One step"}, &d)
	var drafts spec.DraftList
	h.mustCall(t, "GET", "/api/v1/drafts", owner, nil, &drafts)
	if len(drafts.Drafts) != 1 || drafts.Drafts[0].ClientName != "Pixel 9" || drafts.Drafts[0].ClientID == "" {
		t.Fatalf("the draft names the phone: %+v", drafts)
	}
	h.mustCall(t, "POST", fmt.Sprintf("/api/v1/drafts/%s/publish?revision=%d", d.ID, d.Revision), owner, nil, &canvas)

	var page spec.LibraryPage
	h.mustCall(t, "GET", "/api/v1/library", owner, nil, &page)
	if len(page.Items) != 2 {
		t.Fatalf("items %+v", page.Items)
	}
	for _, it := range page.Items {
		if it.ClientName != "Pixel 9" || it.ClientID != drafts.Drafts[0].ClientID || it.Groups.Client != spec.GroupClientPrefix+"Pixel 9" {
			t.Fatalf("%s is the phone's: %+v", it.Title, it)
		}
	}
	if page.Counts == nil || len(page.Counts.Clients) != 1 || page.Counts.Clients[0].Key != "c:Pixel 9" || page.Counts.Clients[0].Name != "Pixel 9" ||
		page.Counts.Clients[0].Total != 2 {
		t.Fatalf("counts %+v", page.Counts)
	}
}
