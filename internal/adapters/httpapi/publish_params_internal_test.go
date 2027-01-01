package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPublishParsesItsQueryOnce(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/?revision=2&base_version=1&keep=true", nil)
	once := testing.AllocsPerRun(100, func() { _ = r.URL.Query() })
	got := testing.AllocsPerRun(100, func() {
		in, err := publishDraftInput(r)
		if err != nil || in.Revision != 2 || in.BaseVersion != 1 || !in.Keep {
			t.Fatalf("publish: %+v, %v", in, err)
		}
	})
	if got > once {
		t.Errorf("publish query took %.0f allocations, one parse takes %.0f", got, once)
	}
}

func TestPublishTakesTheVersionItsWordsWereBegunOn(t *testing.T) {
	in, err := publishDraftInput(httptest.NewRequest(http.MethodPost, "/?revision=2&keep=true&written_on=3", nil))
	if err != nil || in.WrittenOn != 3 || !in.Keep {
		t.Fatalf("publish: %+v, %v", in, err)
	}
	if _, err := publishDraftInput(httptest.NewRequest(http.MethodPost, "/?revision=2&keep=true&written_on=x", nil)); err == nil {
		t.Error("a written_on that is no number was taken")
	}
}
