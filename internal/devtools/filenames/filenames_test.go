package filenames

import (
	"reflect"
	"testing"
)

func TestClashes(t *testing.T) {
	const phone = "client/apps/mobile/src/"
	for name, c := range map[string]struct {
		files []string
		want  [][2]string
	}{
		"only capitals":                 {[]string{"docs/Read.md", "docs/read.md"}, [][2]string{{"docs/Read.md", "docs/read.md"}}},
		"other folders":                 {[]string{"a/Read.md", "b/read.md"}, nil},
		"phone, without the ending":     {[]string{phone + "Steps.tsx", phone + "steps.ts"}, [][2]string{{phone + "Steps.tsx", phone + "steps.ts"}}},
		"phone, extension case":         {[]string{phone + "steps.TS", phone + "steps.ts"}, [][2]string{{phone + "steps.TS", phone + "steps.ts"}}},
		"phone, not code":               {[]string{"client/apps/mobile/App.tsx", "client/apps/mobile/app.json"}, nil},
		"phone, extensionless asset":    {[]string{phone + "Steps", phone + "steps.ts"}, nil},
		"phone, only report once":       {[]string{phone + "Steps.ts", phone + "steps.ts"}, [][2]string{{phone + "Steps.ts", phone + "steps.ts"}}},
		"phone, the same capitals":      {[]string{phone + "steps.ts", phone + "steps.tsx"}, nil},
		"phone, a test beside its code": {[]string{phone + "Steps.tsx", phone + "steps.test.tsx"}, nil},
		"web, imports name the ending":  {[]string{"client/apps/web/src/Sketch.tsx", "client/apps/web/src/sketch.ts"}, nil},
	} {
		if got := Clashes(c.files); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Clashes = %v, want %v", name, got, c.want)
		}
	}
}
