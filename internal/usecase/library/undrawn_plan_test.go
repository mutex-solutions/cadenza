package library

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

type chartOnly struct{ Files }

func (chartOnly) ConfirmAgent(context.Context, kernel.OwnerID, string, []media.FileRef) error {
	return nil
}

func (chartOnly) Check(context.Context, kernel.OwnerID, string, int, json.RawMessage) (Checked, error) {
	return Checked{View: json.RawMessage(`{"slots":[{"block":"chart","value":{"mrak":"bar"}}]}`)}, nil
}

func TestChartWarningIsReadyBeforeTheWrite(t *testing.T) {
	s := NewService(Deps{Templates: chartOnly{}, Files: chartOnly{}, Clock: kernel.NewFakeClock(time.Unix(1, 0))})
	plan, err := s.planPost(t.Context(), Actor{}, ShowInput{Attachments: []AttachmentInput{{Template: "chart", Data: []byte(`{}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.undrawn, "mrak") {
		t.Errorf("before the write, the chart warning is %q", plan.undrawn)
	}
}
