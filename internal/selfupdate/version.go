package selfupdate

import (
	"encoding/json"
	"errors"
	"strings"
)

// ParseVersion reads what `<program> version` printed, in any release's
// format: JSON ({"cadenza": "0.3.0"}) or plain text ("cadenza 0.3.0",
// "cadenza-server v0.3.0"). The version comes back without the "v".
func ParseVersion(out []byte) (string, error) {
	var m map[string]string
	if json.Unmarshal(out, &m) == nil {
		for _, k := range []string{"cadenza", "cadenza-server"} {
			if v := m[k]; v != "" {
				return strings.TrimPrefix(v, "v"), nil
			}
		}
		return "", errors.New("the version output names no version")
	}
	f := strings.Fields(string(out))
	if len(f) == 0 {
		return "", errors.New("the version output is empty")
	}
	return strings.TrimPrefix(f[len(f)-1], "v"), nil
}
