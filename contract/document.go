package contract

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const assertionIDPattern = `[A-Za-z]+-\d+[A-Za-z0-9_-]*`

var declarationRE = regexp.MustCompile(`^(` + assertionIDPattern + `)(?:[ \t]+\[([^\[\]]+)\])?$`)

// ResolutionIssue is a static error in an assertion declaration or resolution.
type ResolutionIssue struct {
	Subject string
	Message string
}

// Document contains the active assertions and the supersession metadata of a contract.
type Document struct {
	Assertions []Assertion
	Issues     []ResolutionIssue

	unresolved   map[string][]string
	replacements map[string]bool
	activeText   string
}

// ParseDocument reads active assertions and validates resolution metadata. Errors
// in that metadata are reported as Issues so a run can still evaluate active assertions.
func ParseDocument(r io.Reader) (Document, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return Document{}, err
	}
	active, retired := splitRetired(string(raw))
	declarations := make(map[string][]string)
	assertions, err := parseAssertions(active, func(name, value string) {
		declarations[name] = append(declarations[name], value)
	})
	if err != nil {
		return Document{}, err
	}
	doc := Document{
		Assertions:   assertions,
		activeText:   active,
		replacements: make(map[string]bool),
		unresolved:   make(map[string][]string),
	}
	activeIDs := make(map[string]int)
	for _, a := range assertions {
		activeIDs[a.Name]++
	}
	resolved, recorded := doc.readResolutions(retired, activeIDs)
	for _, a := range assertions {
		seen := make(map[string]bool)
		for _, declaration := range declarations[a.Name] {
			m := declarationRE.FindStringSubmatch(declaration)
			if m == nil || !validLabels(m[2], false) {
				doc.issue(a.Name, "invalid Supersedes: %q", declaration)
				continue
			}
			old := m[1]
			switch {
			case old == a.Name:
				doc.issue(a.Name, "Supersedes names the declaring assertion itself")
			case seen[old]:
				doc.issue(a.Name, "duplicate Supersedes: %s", old)
			case activeIDs[old] == 0 && !recorded[old]:
				doc.issue(a.Name, "Supersedes names unknown assertion %s", old)
			case !resolved[old][a.Name]:
				doc.issue(a.Name, "unresolved Supersedes: %s", old)
				if activeIDs[old] == 1 && activeIDs[a.Name] == 1 {
					doc.unresolved[old] = append(doc.unresolved[old], a.Name)
				}
			}
			seen[old] = true
		}
	}
	return doc, nil
}

func validLabels(list string, quoted bool) bool {
	if list == "" {
		return true
	}
	seen := make(map[string]bool)
	for _, label := range strings.Split(list, ",") {
		label = strings.TrimSpace(label)
		if quoted {
			label = strings.Trim(strings.TrimPrefix(label, "`"), "`")
		}
		if label == "" || seen[label] {
			return false
		}
		seen[label] = true
	}
	return true
}

func (doc *Document) issue(subject, format string, args ...any) {
	doc.Issues = append(doc.Issues, ResolutionIssue{subject, fmt.Sprintf(format, args...)})
}

// DocumentResult includes the passing proposals behind a CONFLICT result.
type DocumentResult struct {
	Result
	SupersededBy []string `json:"superseded_by,omitempty"`
}

// Run executes the active assertions and classifies conflicts after their results are known.
func (doc Document) Run(ctx context.Context, env Env) []DocumentResult {
	results := Run(ctx, doc.Assertions, env)
	statuses := make(map[string]Status, len(results))
	for _, r := range results {
		statuses[r.Name] = r.Status
	}
	classified := make([]DocumentResult, len(results))
	for i, r := range results {
		classified[i].Result = r
		if r.Status != FAIL {
			continue
		}
		var passing []string
		for _, newer := range doc.unresolved[r.Name] {
			if statuses[newer] == PASS {
				passing = append(passing, newer)
			}
		}
		if len(passing) > 0 {
			classified[i].Status = CONFLICT
			classified[i].SupersededBy = passing
		}
	}
	return classified
}

// IsReplacement reports whether an active assertion is named by a valid resolution.
func (doc Document) IsReplacement(id string) bool {
	return doc.replacements[id]
}

// ActiveText returns the contract text before its Retired assertions section.
func (doc Document) ActiveText() string {
	return doc.activeText
}

// splitRetired keeps the exact line endings for hashing the quoted text.
func splitRetired(src string) (active, retired string) {
	offset := 0
	var fence string
	for _, line := range strings.SplitAfter(src, "\n") {
		s := strings.TrimSpace(line)
		if fence == "" && s == "## Retired assertions" {
			return src[:offset], src[offset+len(line):]
		}
		offset += len(line)
		if fence != "" {
			if strings.HasPrefix(s, fence) && strings.Trim(s, fence[:1]) == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~") {
			fence = s[:len(s)-len(strings.TrimLeft(s, s[:1]))]
		}
	}
	return src, ""
}

var idTokenRE = regexp.MustCompile(`[A-Za-z0-9_-]+`)
var assertionIDRE = regexp.MustCompile(`^` + assertionIDPattern + `$`)

func idWords(s string) []string {
	var ids []string
	for _, token := range idTokenRE.FindAllString(s, -1) {
		if assertionIDRE.MatchString(token) {
			ids = append(ids, token)
		}
	}
	return ids
}
