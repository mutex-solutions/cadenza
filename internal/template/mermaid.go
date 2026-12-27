package template

import (
	"regexp"
	"strings"
)

// The rules here follow the grammar of the Mermaid the viewer has. A test in
// the viewer gives every diagram of testdata/mermaid.json to that Mermaid.

var (
	mermaidFront    = regexp.MustCompile(`^\s*---[^\S\n]*\n(?s:.*?)\n\s*---[^\S\n]*(?:\n|$)`)
	mermaidSettings = regexp.MustCompile(`%%\{(?s:.*?)\}%%`)
	mermaidComment  = regexp.MustCompile(`(?m)^[^\S\n]*%%[^\n]*$`)
	mermaidWord     = regexp.MustCompile(`^[A-Za-z][\w-]*`)
)

// mermaidTypes are the first words of a diagram.
var mermaidTypes = []string{
	"flowchart", "graph", "sequenceDiagram", "classDiagram", "stateDiagram", "erDiagram", "gantt", "pie", "mindmap", "timeline",
	"gitGraph", "journey", "quadrantChart", "xychart", "requirement", "C4Context", "C4Container", "C4Component", "C4Dynamic",
	"C4Deployment", "kanban", "sankey", "packet", "radar-beta", "block", "treeView-beta", "architecture", "eventmodeling", "ishikawa",
	"venn-beta", "treemap", "usecase-beta", "cynefin-beta", "railroad", "agentflow-beta", "swimlane-beta", "info",
}

// mermaidMistakes finds what Mermaid refuses in a diagram's source.
func mermaidMistakes(source string) []mistake {
	src := strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
	for _, re := range []*regexp.Regexp{mermaidFront, mermaidSettings, mermaidComment} {
		src = re.ReplaceAllStringFunc(src, onlyLines)
	}
	body := strings.TrimLeft(src, " \t\n")
	line := 1 + strings.Count(src[:len(src)-len(body)], "\n")
	if strings.HasPrefix(body, "```") {
		return []mistake{{line, "the source starts with a Markdown fence", "leave out the ``` lines: the value is Mermaid alone"}}
	}
	word := mermaidWord.FindString(body)
	if !knownDiagram(word) {
		return []mistake{{line, "the source doesn't start with a kind of diagram", `write one first, such as "flowchart TD" or "sequenceDiagram", with its capitals`}}
	}
	switch {
	case strings.HasPrefix(word, "flowchart"), strings.HasPrefix(word, "graph"):
		return flowMistakes(body, line)
	case strings.HasPrefix(word, "sequenceDiagram"):
		return sequenceMistakes(body, line)
	case strings.HasPrefix(word, "stateDiagram"), strings.HasPrefix(word, "classDiagram"):
		return braceMistakes(body, line)
	case strings.HasPrefix(word, "erDiagram"):
		return append(relationMistakes(body, line), braceMistakes(body, line)...)
	case strings.HasPrefix(word, "pie"):
		return pieMistakes(body, line)
	}
	return nil
}

func knownDiagram(word string) bool {
	for _, t := range mermaidTypes {
		if strings.HasPrefix(word, t) || t == "ishikawa" && strings.HasPrefix(strings.ToLower(word), t) {
			return true
		}
	}
	return false
}

// onlyLines is as many empty lines as s has, so that the lines keep their numbers.
func onlyLines(s string) string { return strings.Repeat("\n", strings.Count(s, "\n")) }

// braceMistakes finds a "{" at the end of a line that no line closes.
func braceMistakes(body string, line int) []mistake {
	var open []mistake
	for i, l := range strings.Split(body, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasSuffix(l, "{"):
			open = append(open, mistake{line + i, shown(l) + " is never closed", `add a line with "}"`})
		case l == "}" && len(open) > 0:
			open = open[:len(open)-1]
		}
	}
	return open
}

var (
	sequenceOpens = regexp.MustCompile(`(?i)^(?:loop|rect|opt|alt|par|par_over|critical|break|box)\b`)
	sequenceEnd   = regexp.MustCompile(`(?i)^end\b`)
	sequenceArrow = regexp.MustCompile(`^[^:]*?--?>>[+-]?\s*[^:\s][^:]*$`)
	// entity is a character by its name or number, such as #59; or #quot;.
	entity = regexp.MustCompile(`#\w+;`)
	// sequenceSays starts a statement that may follow a ";".
	sequenceSays = regexp.MustCompile(`(?i)^(?:loop|rect|opt|alt|else|par|par_over|and|critical|option|break|box|end|note|participant|actor|create|destroy|activate|deactivate|autonumber|title|links?|properties|details)\b|-[->x)|/\\]|[|/\\]-`)
)

func sequenceMistakes(body string, line int) []mistake {
	var out, open []mistake
	for i, l := range strings.Split(body, "\n") {
		if i == 0 {
			continue
		}
		at := line + i
		l, _, _ = strings.Cut(entity.ReplaceAllString(l, ""), "#") // the rest is a comment
		before := ""
		for part := range strings.SplitSeq(l, ";") {
			said := strings.TrimSpace(part)
			switch {
			case sequenceOpens.MatchString(said):
				open = append(open, mistake{at, shown(said) + ` is never closed`, `add a line with "end"`})
			case sequenceEnd.MatchString(said) && len(open) > 0:
				open = open[:len(open)-1]
			case sequenceEnd.MatchString(said):
				out = append(out, mistake{at, `this "end" closes nothing`, "leave it out"})
			case sequenceArrow.MatchString(said):
				out = append(out, mistake{at, shown(said) + " has no message", "write " + shown(said) + ": what it says"})
			case said != "" && strings.Contains(before, ":") && !sequenceSays.MatchString(said):
				out = append(out, mistake{at, `the ";" ends the message`, `write "," or #59; instead`})
			}
			before = said
		}
	}
	return append(out, open...)
}

var (
	erRelation = regexp.MustCompile(`^\S+\s+[|}][|o](?:--|\.\.)[|o][|{]\s+[^\s:]+$`)
	pieSlice   = regexp.MustCompile(`^([^"\s:][^":]*?)\s*:\s*([\d.]+)$`)
)

func relationMistakes(body string, line int) []mistake {
	return eachLine(body, line, func(l string) (string, string) {
		if !erRelation.MatchString(l) {
			return "", ""
		}
		return shown(l) + " has no words for the relation", "write " + shown(l) + " : has"
	})
}

func pieMistakes(body string, line int) []mistake {
	return eachLine(body, line, func(l string) (string, string) {
		m := pieSlice.FindStringSubmatch(l)
		if m == nil || strings.HasPrefix(l, "title") || strings.HasPrefix(l, "acc") {
			return "", ""
		}
		return shown(l) + " has no quotes around the name", `write "` + shown(m[1]) + `" : ` + m[2]
	})
}

// eachLine asks about every line after the first what is wrong and the fix.
func eachLine(body string, line int, ask func(l string) (what, fix string)) []mistake {
	var out []mistake
	for i, l := range strings.Split(body, "\n") {
		if i == 0 {
			continue
		}
		if what, fix := ask(strings.TrimSpace(l)); what != "" {
			out = append(out, mistake{line + i, what, fix})
		}
	}
	return out
}
