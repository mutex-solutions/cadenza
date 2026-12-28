package mcptools

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func resultText(t *testing.T, v any, err error) string {
	t.Helper()
	text, ok := Result(v, err).Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatal("the result has no text")
	}
	return text.Text
}

// The JSON of a result has what nobody sees and what turns text around as
// escapes; a program reads the same words.
func TestAResultEscapesSignsNobodySees(t *testing.T) {
	for name, sign := range map[string]string{
		"escape": "\x1b", "delete": "\x7f", "C1 control": "\u009b", "direction override": "\u202e", "isolate": "\u2066",
		"line separator": "\u2028", "left-to-right mark": "\u200e", "zero width space": "\u200b", "byte order mark": "\ufeff",
		"tag": "\U000e0061", "a blank that is no space": "\u2800",
	} {
		title := "ok" + sign + "2J"
		text := resultText(t, map[string]string{"title": title}, nil)
		if strings.Contains(text, sign) {
			t.Errorf("%s: it is in the JSON as it is: %+q", name, text)
		}
		var read map[string]string
		if err := json.Unmarshal([]byte(text), &read); err != nil || read["title"] != title {
			t.Errorf("%s: a program reads %+q %v", name, read["title"], err)
		}
		for _, err := range []error{errors.New(title), kernel.Invalid("%s", title), kernel.Invalid("no").WithFix("%s", title)} {
			if text := resultText(t, nil, err); strings.Contains(text, sign) || !strings.Contains(text, `ok\u`) {
				t.Errorf("%s: an error reads %+q", name, text)
			}
		}
	}
}

func TestAResultKeepsOrdinaryWords(t *testing.T) {
	const words = "Chia sẻ\n\tمرحبا می\u200cخواهم שלום ශ\u0dca\u200dරී 週報 👩\u200d👩\u200d👧 ❤\ufe0f \U0001f3f4\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f <a> & \"b\" \\u009b"
	text := resultText(t, map[string]string{"body": words}, nil)
	inJSON := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\t", `\t`, `"`, `\"`).Replace(words)
	if text != `{"body":"`+inJSON+`"}` {
		t.Errorf("the JSON is %+q", text)
	}
	if text := resultText(t, nil, errors.New(words)); text != words {
		t.Errorf("the error is %+q", text)
	}
	if text := resultText(t, nil, errors.New("a\r\nb")); text != "a\nb" {
		t.Errorf("the error is %+q", text)
	}
}
