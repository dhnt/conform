package contract

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	resolutionHeadingRE = regexp.MustCompile(`^### Resolution: (` + assertionIDPattern + `) superseded (in part )?by (.+)$`)
	retiredHeadingRE    = regexp.MustCompile(`^### (` + assertionIDPattern + `)$`)
	supersededWholeRE   = regexp.MustCompile(`^(` + assertionIDPattern + `) \(whole\)\.?$`)
	supersededPartRE    = regexp.MustCompile("^(" + assertionIDPattern + "),(?: its)? (.+?) fields? only(?:[.:].*)?$")
	recordFieldRE       = regexp.MustCompile(`^- \*\*(.+?):\*\*\s*(.*)$`)
	rulingLabelRE       = regexp.MustCompile(`^Ruling \(([^,]+), (\d{4}-\d\d-\d\d)\)$`)
	inheritedRulingRE   = regexp.MustCompile(`^as for (` + assertionIDPattern + `) above\.$`)
	idListRE            = regexp.MustCompile(`^` + assertionIDPattern + `(?:(?:, and | and |, )` + assertionIDPattern + `)*$`)
	recordHashRE        = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func (doc *Document) readResolutions(section string, active map[string]int) (resolved map[string]map[string]bool, recorded map[string]bool) {
	resolved = make(map[string]map[string]bool)
	recorded = make(map[string]bool)
	lines := strings.SplitAfter(section, "\n")
	for i := 0; i < len(lines); {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "### Resolution:") {
			if strings.HasPrefix(line, "#") || strings.HasPrefix(line, ">") {
				doc.issue("CONTRACT.md", "unexpected heading or blockquote in Retired assertions: %s", line)
			}
			i++
			continue
		}

		end := i + 1
		for end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "### Resolution:") {
			end++
		}
		m := resolutionHeadingRE.FindStringSubmatch(line)
		if m == nil {
			doc.issue("CONTRACT.md", "invalid resolution heading: %s", line)
			i = end
			continue
		}

		id := m[1]
		before := len(doc.Issues)
		if recorded[id] {
			doc.issue(id, "duplicate resolution record")
			delete(resolved, id)
		}
		if active[id] != 0 {
			doc.issue(id, "retired assertion ID is also active")
		}
		by := doc.readResolution(id, m[2] != "", m[3], lines[i+1:end], active, resolved)
		recorded[id] = true
		if len(doc.Issues) == before {
			resolved[id] = make(map[string]bool)
			for _, replacement := range by {
				resolved[id][replacement] = true
			}
			for _, replacement := range by {
				doc.replacements[replacement] = true
			}
		}
		i = end
	}
	return resolved, recorded
}

func (doc *Document) readResolution(id string, partial bool, heading string, lines []string, active map[string]int, earlier map[string]map[string]bool) []string {
	fieldOrder := []string{"Superseded", "By", "Still valid", "Ruling", "Original sha256"}
	fields := make(map[string]string)
	lastField := -1
	rulingLabel := ""
	var original strings.Builder
	quoted, quoteEnded, blank := false, false, false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "> ") || raw == ">\n" || raw == ">\r\n" {
			if !quoted && !blank || quoteEnded {
				doc.issue(id, "retired assertion must be one blockquote following a blank line")
			}
			quoted = true
			if text, ok := strings.CutPrefix(raw, "> "); ok {
				original.WriteString(text)
			} else {
				original.WriteString(raw[1:])
			}
			continue
		}
		blank = line == ""
		if quoted {
			quoteEnded = true
		}
		if blank {
			continue
		}
		m := recordFieldRE.FindStringSubmatch(line)
		if quoted || m == nil {
			doc.issue(id, "unexpected text in resolution record: %s", line)
			continue
		}
		name, value := m[1], m[2]
		if name == "Ruling" || strings.HasPrefix(name, "Ruling (") {
			rulingLabel = name
			name = "Ruling"
		}
		order := slices.Index(fieldOrder, name)
		switch {
		case order < 0:
			doc.issue(id, "unknown resolution field %s", name)
			continue
		case order == lastField:
			doc.issue(id, "duplicate resolution field %s", name)
		case order < lastField:
			doc.issue(id, "resolution field %s is out of order", name)
		}
		lastField = max(lastField, order)
		fields[name] = value
	}
	for _, name := range []string{"Superseded", "By", "Ruling", "Original sha256"} {
		if fields[name] == "" {
			doc.issue(id, "missing %s field", name)
		}
	}

	doc.checkOriginal(id, original.String(), fields["Original sha256"])
	doc.checkRuling(id, rulingLabel, fields["Ruling"], earlier)

	headBy, headRestated, hasRestated := strings.Cut(heading, ", restated as ")
	if hasRestated != partial {
		doc.issue(id, "resolution heading must state restatements for a partial supersession only")
	}
	by := doc.checkIDs(id, "By", fields["By"], headBy, active)
	if partial {
		m := supersededPartRE.FindStringSubmatch(fields["Superseded"])
		if m == nil || m[1] != id || !validLabels(m[2], true) {
			doc.issue(id, "Superseded field must name %s and the replaced parts", id)
		}
		doc.checkIDs(id, "Still valid", fields["Still valid"], headRestated, active)
	} else {
		m := supersededWholeRE.FindStringSubmatch(fields["Superseded"])
		if m == nil || m[1] != id {
			doc.issue(id, "Superseded field must name %s (whole)", id)
		}
		if _, exists := fields["Still valid"]; exists {
			doc.issue(id, "Still valid is only allowed for a partial supersession")
		}
	}
	return by
}

func (doc *Document) checkOriginal(id, original, hash string) {
	first, _, _ := strings.Cut(original, "\n")
	m := retiredHeadingRE.FindStringSubmatch(strings.TrimSuffix(first, "\r"))
	if m == nil || m[1] != id {
		doc.issue(id, "expected blockquoted original assertion headed ### %s", id)
	}
	body, terminated := strings.CutSuffix(original, "\n")
	last := body[strings.LastIndex(body, "\n")+1:]
	if !terminated || !exitRe.MatchString(strings.TrimSuffix(last, "\r")) {
		doc.issue(id, "blockquoted original must end with its exit line and a newline")
	}
	if assertions, err := parseAssertions(original, nil); err != nil || len(assertions) != 1 || assertions[0].Kind != "cli" {
		doc.issue(id, "blockquoted original must contain one console assertion")
	}
	if !recordHashRE.MatchString(hash) {
		doc.issue(id, "Original sha256 must be 64 lowercase hex digits")
	} else if actual := fmt.Sprintf("%x", sha256.Sum256([]byte(original))); actual != hash {
		doc.issue(id, "Original sha256 does not match unquoted text (got %s)", actual)
	}
}

func (doc *Document) checkRuling(id, label, value string, earlier map[string]map[string]bool) {
	if label == "Ruling" {
		m := inheritedRulingRE.FindStringSubmatch(value)
		if m == nil || m[1] == id || earlier[m[1]] == nil {
			doc.issue(id, "inherited Ruling must name a valid earlier resolution record")
		}
		return
	}
	m := rulingLabelRE.FindStringSubmatch(label)
	endQuote := strings.LastIndexByte(value, '"')
	if m == nil || strings.TrimSpace(m[1]) == "" || !strings.HasPrefix(value, `"`) || endQuote <= 1 || strings.TrimSpace(value[1:endQuote]) == "" {
		doc.issue(id, "Ruling requires an approver, a date and quoted words")
		return
	}
	if _, err := time.Parse(time.DateOnly, m[2]); err != nil {
		doc.issue(id, "invalid Ruling date %s", m[2])
	}
}

func (doc *Document) checkIDs(id, field, body, heading string, active map[string]int) []string {
	ids := idWords(body)
	if len(ids) == 0 {
		doc.issue(id, "%s must name at least one active assertion", field)
	}
	headIDs := idWords(heading)
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	slices.Sort(headIDs)
	if !idListRE.MatchString(heading) || !slices.Equal(slices.Compact(sorted), slices.Compact(headIDs)) {
		doc.issue(id, "%s assertion IDs do not match the resolution heading", field)
	}
	for _, ref := range slices.Compact(sorted) {
		if active[ref] != 1 {
			doc.issue(id, "%s names %s, which must identify one active assertion", field, ref)
		}
	}
	return ids
}
