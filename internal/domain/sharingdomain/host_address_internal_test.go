package sharingdomain

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestServerAddressBytes(t *testing.T) {
	address := "https://" + strings.Repeat("é", 146)
	if _, err := HostURL(address, false); err != nil {
		t.Fatal(err)
	}
	if _, err := HostURL(address+"a", false); !kernel.Is(err, kernel.KindInvalid) {
		t.Errorf("301 bytes: %v", err)
	}
}
