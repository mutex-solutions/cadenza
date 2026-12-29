package librarydomain

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
)

func TestPlacesMatchFoldsEveryLanguage(t *testing.T) {
	p := Places{Machines: []Place{{"m_1", "VM-MÜNCHEN"}, {"m_2", "macbook"}}, Agents: []string{"claude-code", "codex", "dsh"},
		Repos: []string{"acme/Straße"}}
	got := p.Match([]string{"münchen", "co", "straße", "seek", "zzz"}, strings.ToLower, accessdomain.AgentLabel)
	want := []PlaceMatch{
		{MachineIDs: []string{"m_1"}},
		{Agents: []string{"claude-code", "codex"}},
		{Repos: []string{"acme/Straße"}},
		{Agents: []string{"dsh"}},
		{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestAPlaceMatchIsEmptyOnlyWithoutAnyName(t *testing.T) {
	if !(PlaceMatch{}).Empty() {
		t.Error("a word that matches no name isn't empty")
	}
	for _, m := range []PlaceMatch{{MachineIDs: []string{"m_1"}}, {Agents: []string{"codex"}}, {Repos: []string{"acme/app"}}} {
		if m.Empty() {
			t.Errorf("%+v is empty", m)
		}
	}
}
