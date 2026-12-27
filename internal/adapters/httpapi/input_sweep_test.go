package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Every endpoint with a body is sent bodies no honest client sends: very long
// text, control and direction characters, numbers at the edge, long lists and
// deep JSON. None may answer with a server error. Use -v to see one line
// for each answer.
func TestHostileBodiesNeverGiveAServerError(t *testing.T) {
	var lines []string
	for _, e := range spec.Endpoints {
		if e.Input == nil || e.Method == http.MethodGet || e.Auth == spec.AuthHostKey {
			continue
		}
		for _, v := range sweepVariants {
			// Close the server and its in-memory database before the next case.
			t.Run(e.Name+"/"+v.name, func(t *testing.T) {
				h, owner, agent, made := libraryHarness(t)
				machine := h.Machine(t, "vm-04")
				tokens := map[spec.Auth][]string{spec.AuthNone: {""}, spec.AuthMachine: {machine}, spec.AuthSession: {agent},
					spec.AuthOwner: {owner}, spec.AuthAny: {owner, agent}}[e.Auth]
				for i, token := range tokens {
					for _, id := range []string{made[0], "x"} {
						path := strings.NewReplacer("{id}", id, "{name}", "note", "{sha256}", sha("page"), "{category}", "questions",
							"{code}", id, "{person}", id).Replace(e.Path)
						body, _ := json.Marshal(sweepFill(reflect.TypeOf(e.Input), v, 0).Interface())
						req, _ := http.NewRequest(e.Method, h.srv.URL+path, bytes.NewReader(body))
						req.Header.Set("Content-Type", "application/json")
						if token != "" {
							req.Header.Set("Authorization", "Bearer "+token)
						}
						res, err := http.DefaultClient.Do(req)
						if err != nil {
							t.Fatalf("%s %s: %v", e.Name, v.name, err)
						}
						raw, _ := io.ReadAll(res.Body)
						res.Body.Close()
						var eb spec.Error
						_ = json.Unmarshal(raw, &eb)
						lines = append(lines, fmt.Sprintf("%d\t%s\t%s\ttoken%d\tid=%.4s\t%dB\t%.110s", res.StatusCode, e.Name, v.name, i, id, len(body), eb.Error.Message))
						if res.StatusCode >= 500 && res.StatusCode != http.StatusServiceUnavailable {
							t.Errorf("%s (%s %s) with %s: %d %.200s", e.Name, e.Method, e.Path, v.name, res.StatusCode, raw)
						}
						if !strings.Contains(e.Path, "{") {
							break
						}
					}
				}
			})
		}
	}
	if testing.Verbose() {
		sort.Strings(lines)
		t.Log(strings.Join(lines, "\n"))
	}
}

type sweepVariant struct {
	name string
	text string
	num  int64
	list int
	raw  string
}

var sweepVariants = []sweepVariant{
	{name: "long", text: strings.Repeat("a", 20000), num: math.MaxInt64, list: 2, raw: `"` + strings.Repeat("a", 20000) + `"`},
	{name: "unseen", text: "x\u202Ey\r\nz\x1b[31m\u2028\u200f\ufeff<script>alert(1)</script>", num: -1, list: 1, raw: `{"a":"\u202e\r\n"}`},
	{name: "marks", text: "ก" + strings.Repeat("\u0e47", 3000), num: math.MinInt64, list: 1, raw: `-1e999`},
	{name: "many", text: "b", num: 1 << 53, list: 3000, raw: `[` + strings.Repeat(`0,`, 3000) + `0]`},
	{name: "deep", text: "", num: 0, list: 0, raw: strings.Repeat("[", 9000) + strings.Repeat("]", 9000)},
}

var rawMessage = reflect.TypeOf(json.RawMessage(nil))

// sweepFill is a value of type t with every field set from v.
func sweepFill(t reflect.Type, v sweepVariant, depth int) reflect.Value {
	out := reflect.New(t).Elem()
	if t == rawMessage {
		out.SetBytes([]byte(v.raw))
		return out
	}
	switch t.Kind() {
	case reflect.Pointer:
		if depth > 4 {
			return out
		}
		p := reflect.New(t.Elem())
		p.Elem().Set(sweepFill(t.Elem(), v, depth+1))
		return p
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if t.Field(i).IsExported() && out.Field(i).CanSet() {
				out.Field(i).Set(sweepFill(t.Field(i).Type, v, depth+1))
			}
		}
	case reflect.String:
		out.SetString(v.text)
	case reflect.Int, reflect.Int64, reflect.Int32:
		if t.Kind() == reflect.Int32 {
			out.SetInt(math.MaxInt32)
		} else {
			out.SetInt(v.num)
		}
	case reflect.Float64:
		out.SetFloat(math.MaxFloat64)
	case reflect.Bool:
		out.SetBool(true)
	default:
		return sweepCollection(t, v, depth)
	}
	return out
}

func sweepCollection(t reflect.Type, v sweepVariant, depth int) reflect.Value {
	out := reflect.New(t).Elem()
	switch t.Kind() {
	case reflect.Slice:
		n := v.list
		if depth > 3 && n > 3 {
			n = 3
		}
		s := reflect.MakeSlice(t, n, n)
		for i := 0; i < n; i++ {
			// Exercise the full nested list once, not 3,000 times per list.
			if i == 1 {
				v.list = min(v.list, 3)
			}
			s.Index(i).Set(sweepFill(t.Elem(), v, depth+1))
		}
		return s
	case reflect.Map:
		m := reflect.MakeMap(t)
		if t.Key().Kind() == reflect.String {
			k := reflect.New(t.Key()).Elem()
			k.SetString(v.text)
			m.SetMapIndex(k, sweepFill(t.Elem(), v, depth+1))
		}
		return m
	case reflect.Interface:
		if t.NumMethod() == 0 {
			out.Set(reflect.ValueOf(v.text))
		}
	}
	return out
}

// Keep long lists at both levels without constructing millions of file refs.
func TestSweepKeepsNestedListsLinear(t *testing.T) {
	const n = 30
	input := sweepFill(reflect.TypeFor[spec.SendAnswersInput](), sweepVariant{list: n}, 0).Interface().(spec.SendAnswersInput)
	if len(input.Answers) != n || len(input.Answers[0].Files) != n {
		t.Fatal("expected a full list of answers and a full list of files")
	}
	files := 0
	for _, a := range input.Answers {
		files += len(a.Files)
	}
	if files > 4*n {
		t.Fatalf("%d answers generated %d files, want at most %d", n, files, 4*n)
	}
}
