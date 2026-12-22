package librarydomain

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlacesMatchFoldsEveryLanguage(t *testing.T) {
	p := Places{Machines: []Place{{"m_1", "VM-MÜNCHEN"}, {"m_2", "macbook"}}, Agents: []string{"claude-code", "codex"},
		Repos: []string{"acme/Straße"}}
	got := p.Match([]string{"münchen", "co", "straße", "zzz"}, strings.ToLower)
	want := []PlaceMatch{
		{MachineIDs: []string{"m_1"}},
		{Agents: []string{"claude-code", "codex"}},
		{Repos: []string{"acme/Straße"}},
		{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
