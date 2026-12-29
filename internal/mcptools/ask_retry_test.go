package mcptools

import (
	"strings"
	"testing"
)

func TestAskRetryUsesVisibleText(t *testing.T) {
	ask := func(s string) AskArgs {
		key := "sk-ant-" + "api03-" + strings.Repeat(s, 30)
		return AskArgs{Text: key, Choices: []string{key}, Title: key, NotifyTitle: key, Why: key, IfYes: key, IfNo: key, Recommend: key, Reason: key, Proposal: key}
	}
	if ask("x").Input().RetryID != ask("y").Input().RetryID {
		t.Fatal("hidden text changed retry ID")
	}
	a := AskArgs{Text: "Ship?", Waiting: true}
	if a.Input().RetryID != RetryID(AskArgs{Text: "Ship?"}) {
		t.Fatal("changed existing retry ID")
	}
}
