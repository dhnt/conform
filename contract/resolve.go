package contract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// RetiredHeading is the heading of the last section of a CONTRACT.md that
// holds resolution records (shapeware spec §6b).
const RetiredHeading = "## Retired assertions"

const (
	resolveRecordPrefix = "### Resolution: "
	resolveDateLayout   = "2006-01-02"
)

// ResolveRequest is one owner ruling to record: assertion Old is superseded by
// the active assertion New. The request attributes the ruling to By; it does
// not authenticate it (spec §6b rule 2).
type ResolveRequest struct {
	New      string   // the active assertion that replaces Old
	Old      string   // the assertion to retire
	Parts    []string // field labels, for a partial supersession
	Restated string   // the active assertion restating what still holds (partial only)
	By       string   // the approver, by role
	Ruling   string   // the owner's words, quoted unchanged
	Date     string   // YYYY-MM-DD
}

// ErrResolveRefused marks a request that Resolve refuses. The contract is
// left unchanged.
var ErrResolveRefused = errors.New("resolution refused")

func resolveRefuse(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrResolveRefused, fmt.Sprintf(format, args...))
}

// Resolve retires req.Old in the CONTRACT.md document src: the assertion moves
// word for word, as a blockquote, into the Retired assertions section, under a
// resolution record with the SHA-256 of its original text.
//
// It returns the new document and changed=true. When the record Resolve would
// write for req is already present, it returns src and changed=false. Every
// other request on a retired ID, and every invalid request, is refused with an
// error wrapping ErrResolveRefused. Resolve changes no other byte of src: not
// another assertion, not another record, not the white space the document ends
// in. It only adds, after the last byte, what the new record needs.
//
// Only a console assertion (heading through its "exit:" line) can be retired:
// that is the shape the retired format records. A native ui assertion has no
// "exit:" line and is refused.
func Resolve(src []byte, req ResolveRequest) (out []byte, changed bool, err error) {
	if err := req.validate(); err != nil {
		return nil, false, err
	}
	parsed, err := Parse(bytes.NewReader(src))
	if err != nil {
		return nil, false, resolveRefuse("the contract does not parse: %v", err)
	}
	active := map[string]int{}
	for _, a := range parsed {
		active[a.Name]++
	}

	lines := resolveSplitLines(src)
	retiredAt, err := resolveFindRetired(lines)
	if err != nil {
		return nil, false, err
	}

	if retiredAt >= 0 {
		block, found := resolveExistingBlock(lines[retiredAt+1:], req.Old)
		if found {
			if active[req.Old] > 0 {
				return nil, false, resolveRefuse("%s is both active and retired", req.Old)
			}
			original := UnquoteRetired(resolveQuotedPart(block))
			if err := req.checkActive(active); err != nil {
				return nil, false, err
			}
			if bytes.Equal(block, resolveBlock(req, original)) {
				return src, false, nil
			}
			return nil, false, resolveRefuse("%s is already retired by a different resolution", req.Old)
		}
	}

	switch active[req.Old] {
	case 0:
		return nil, false, resolveRefuse("%s is not an active assertion of this contract", req.Old)
	case 1:
	default:
		return nil, false, resolveRefuse("%s is declared %d times", req.Old, active[req.Old])
	}
	if err := req.checkActive(active); err != nil {
		return nil, false, err
	}

	end := len(lines)
	if retiredAt >= 0 {
		end = retiredAt
	}
	first, last, kind, ok := resolveLocate(lines[:end], req.Old)
	if !ok {
		return nil, false, resolveRefuse("cannot locate the text of %s", req.Old)
	}
	if kind != "cli" {
		return nil, false, resolveRefuse("%s is a native ui assertion: only a console assertion, heading through exit:, can be retired", req.Old)
	}
	original := bytes.Join(lines[first:last+1], nil)
	if !bytes.HasSuffix(original, []byte("\n")) {
		original = append(original, '\n')
	}

	// Take the assertion out. When it stood between two blank lines, drop one
	// of them so the gap it leaves is a single blank line.
	after := last + 1
	if first > 0 && resolveBlank(lines[first-1]) && after < len(lines) && resolveBlank(lines[after]) {
		after++
	}
	var buf bytes.Buffer
	for _, l := range lines[:first] {
		buf.Write(l)
	}
	for _, l := range lines[after:] {
		buf.Write(l)
	}

	// Every byte the document ends in stays. Add only what is missing: the
	// end of an unterminated last line, and one blank line when the document
	// does not already end in one.
	if kept := resolveSplitLines(buf.Bytes()); len(kept) > 0 {
		tail := kept[len(kept)-1]
		if !bytes.HasSuffix(tail, []byte("\n")) {
			buf.WriteByte('\n')
		}
		if !resolveBlank(tail) {
			buf.WriteByte('\n')
		}
	}
	if retiredAt < 0 {
		buf.WriteString(RetiredHeading + "\n\n")
	}
	buf.Write(resolveBlock(req, original))
	return buf.Bytes(), true, nil
}

// RetiredHash is the lowercase hex SHA-256 of an assertion's original text.
func RetiredHash(original []byte) string {
	sum := sha256.Sum256(original)
	return hex.EncodeToString(sum[:])
}

// QuoteRetired turns an assertion's original text into its blockquote: "> "
// before each line, and ">" alone for an empty line.
func QuoteRetired(original []byte) []byte {
	var buf bytes.Buffer
	for _, l := range resolveSplitLines(original) {
		if len(bytes.TrimSuffix(l, []byte("\n"))) == 0 {
			buf.WriteByte('>')
		} else {
			buf.WriteString("> ")
		}
		buf.Write(l)
	}
	return buf.Bytes()
}

// UnquoteRetired is the inverse of QuoteRetired. A line that is not quoted is
// kept as it is.
func UnquoteRetired(quoted []byte) []byte {
	var buf bytes.Buffer
	for _, l := range resolveSplitLines(quoted) {
		switch {
		case bytes.HasPrefix(l, []byte("> ")):
			l = l[2:]
		case bytes.HasPrefix(l, []byte(">")):
			l = l[1:]
		}
		buf.Write(l)
	}
	return buf.Bytes()
}

func (req ResolveRequest) validate() error {
	for _, f := range []struct{ flag, val string }{
		{"the new assertion", req.New},
		{"--supersede", req.Old},
		{"--by", req.By},
		{"--ruling", req.Ruling},
		{"--date", req.Date},
	} {
		if strings.TrimSpace(f.val) == "" {
			return resolveRefuse("%s is required", f.flag)
		}
	}
	for _, f := range []struct{ flag, val string }{
		{"--by", req.By},
		{"--ruling", req.Ruling},
	} {
		if strings.ContainsAny(f.val, "\r\n") {
			return resolveRefuse("%s must be a single line", f.flag)
		}
		if f.val != strings.TrimSpace(f.val) {
			return resolveRefuse("%s must not begin or end with white space", f.flag)
		}
	}
	if strings.ContainsAny(req.By, "(),:*") {
		return resolveRefuse("--by %q: name the approver by role, without punctuation", req.By)
	}
	if t, err := time.Parse(resolveDateLayout, req.Date); err != nil || t.Format(resolveDateLayout) != req.Date {
		return resolveRefuse("--date %q is not a YYYY-MM-DD date", req.Date)
	}
	if req.New == req.Old {
		return resolveRefuse("%s cannot supersede itself", req.Old)
	}
	if len(req.Parts) > 0 && req.Restated == "" {
		return resolveRefuse("--part needs --restated-as: a partial supersession names the assertion that restates what still holds")
	}
	if len(req.Parts) == 0 && req.Restated != "" {
		return resolveRefuse("--restated-as is for a partial supersession; give --part")
	}
	if req.Restated == req.Old {
		return resolveRefuse("%s cannot restate itself", req.Old)
	}
	for _, p := range req.Parts {
		if p == "" || p != strings.TrimSpace(p) || strings.ContainsAny(p, "`,\r\n") {
			return resolveRefuse("invalid --part label %q", p)
		}
	}
	return nil
}

func (req ResolveRequest) checkActive(active map[string]int) error {
	if active[req.New] == 0 {
		return resolveRefuse("%s is not an active assertion of this contract", req.New)
	}
	if req.Restated != "" && active[req.Restated] == 0 {
		return resolveRefuse("%s (--restated-as) is not an active assertion of this contract", req.Restated)
	}
	return nil
}

// resolveBlock is the deterministic text Resolve writes for req: the record, a
// blank line and the quoted original.
func resolveBlock(req ResolveRequest, original []byte) []byte {
	var b bytes.Buffer
	if len(req.Parts) == 0 {
		fmt.Fprintf(&b, "%s%s superseded by %s\n", resolveRecordPrefix, req.Old, req.New)
		fmt.Fprintf(&b, "- **Superseded:** %s (whole).\n", req.Old)
		fmt.Fprintf(&b, "- **By:** %s.\n", req.New)
	} else {
		labels := make([]string, len(req.Parts))
		for i, p := range req.Parts {
			labels[i] = "`" + p + "`"
		}
		noun := "field"
		if len(labels) > 1 {
			noun = "fields"
		}
		fmt.Fprintf(&b, "%s%s superseded in part by %s, restated as %s\n", resolveRecordPrefix, req.Old, req.New, req.Restated)
		fmt.Fprintf(&b, "- **Superseded:** %s, its %s %s only.\n", req.Old, strings.Join(labels, ", "), noun)
		fmt.Fprintf(&b, "- **By:** %s.\n", req.New)
		fmt.Fprintf(&b, "- **Still valid:** every other part, restated in %s.\n", req.Restated)
	}
	fmt.Fprintf(&b, "- **Ruling (%s, %s):** \"%s\".\n", req.By, req.Date, req.Ruling)
	fmt.Fprintf(&b, "- **Original sha256:** %s\n", RetiredHash(original))
	b.WriteByte('\n')
	b.Write(QuoteRetired(original))
	return b.Bytes()
}

// resolveSplitLines splits b into lines, each keeping its line ending.
func resolveSplitLines(b []byte) [][]byte {
	lines := bytes.SplitAfter(b, []byte("\n"))
	if n := len(lines); n > 0 && len(lines[n-1]) == 0 {
		lines = lines[:n-1]
	}
	return lines
}

func resolveBlank(line []byte) bool { return len(bytes.TrimSpace(line)) == 0 }

// resolveFindRetired returns the index of the Retired assertions heading, or
// -1. The section must be the last "## " section of the document.
func resolveFindRetired(lines [][]byte) (int, error) {
	at := -1
	inFence := false
	for i, l := range lines {
		s := strings.TrimRight(string(l), " \t\r\n")
		if strings.HasPrefix(strings.TrimSpace(s), "```") {
			inFence = !inFence
			continue
		}
		if inFence || !strings.HasPrefix(s, "## ") {
			continue
		}
		if at >= 0 {
			if s == RetiredHeading {
				return 0, resolveRefuse("the contract has two %q sections", RetiredHeading)
			}
			return 0, resolveRefuse("%q is not the last section: %q follows it", RetiredHeading, s)
		}
		if s == RetiredHeading {
			at = i
		}
	}
	return at, nil
}

// resolveExistingBlock finds, in the lines of the Retired section, the record
// that retires id together with its blockquote, without trailing blank lines.
func resolveExistingBlock(section [][]byte, id string) ([]byte, bool) {
	start := -1
	end := len(section)
	for i, l := range section {
		s := string(l)
		if !strings.HasPrefix(s, resolveRecordPrefix) {
			continue
		}
		if start >= 0 {
			end = i
			break
		}
		if strings.HasPrefix(s, resolveRecordPrefix+id+" superseded ") {
			start = i
		}
	}
	if start < 0 {
		// A quoted heading with no record is still a retired ID.
		for _, l := range section {
			if m := headingRe.FindStringSubmatch(strings.TrimSpace(string(UnquoteRetired(l)))); m != nil && m[1] == id && bytes.HasPrefix(l, []byte(">")) {
				return nil, true
			}
		}
		return nil, false
	}
	for end > start && resolveBlank(section[end-1]) {
		end--
	}
	return bytes.Join(section[start:end], nil), true
}

// resolveQuotedPart returns the blockquote lines of a record block.
func resolveQuotedPart(block []byte) []byte {
	var buf bytes.Buffer
	for _, l := range resolveSplitLines(block) {
		if bytes.HasPrefix(l, []byte(">")) {
			buf.Write(l)
		}
	}
	return buf.Bytes()
}

// resolveLocate returns the first and last line of the active assertion id:
// its heading through its "exit:" line (a ui assertion has none and ends at
// its closing fence), and its kind, "cli" or "ui". It walks the document the
// way Parse does.
func resolveLocate(lines [][]byte, id string) (first, last int, kind string, ok bool) {
	trim := func(i int) string { return strings.TrimSpace(string(lines[i])) }
	i := 0
	for i < len(lines) {
		m := headingRe.FindStringSubmatch(trim(i))
		if m == nil {
			i++
			continue
		}
		start := i
		i++
		kind = ""
		for i < len(lines) {
			s := trim(i)
			if strings.HasPrefix(s, "```console") {
				kind = "cli"
				break
			}
			if s == "```ui" {
				kind = "ui"
				break
			}
			if headingRe.MatchString(s) {
				break
			}
			i++
		}
		if kind == "" {
			return 0, 0, "", false
		}
		i++
		for i < len(lines) && !strings.HasPrefix(trim(i), "```") {
			i++
		}
		if i >= len(lines) {
			return 0, 0, "", false
		}
		stop := i // the closing fence
		i++
		if kind == "cli" {
			found := false
			for i < len(lines) {
				s := trim(i)
				if headingRe.MatchString(s) {
					break
				}
				if exitRe.MatchString(s) {
					stop = i
					found = true
					i++
					break
				}
				i++
			}
			if !found {
				return 0, 0, "", false
			}
		}
		if m[1] == id {
			return start, stop, kind, true
		}
	}
	return 0, 0, "", false
}
