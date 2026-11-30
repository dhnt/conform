package contract

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The two records nanopipe wrote by hand before conform resolve existed
// (shapeware/ui/CONTRACT.md at nanopipe 1be2d9a2), copied byte for byte.
const (
	nanopipeUI08Hash = "b565df19e6f751b2f6964f6fb7b84c877694ed4d11704d1d11e00cbcd757a071"
	nanopipeUI04Hash = "297956095ec0f9e854123c37ad65caa776c78829326d6617334555c591ec6284"
)

func nanopipeRecords(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "nanopipe-retired", "records.md"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// nanopipeQuoted returns the blockquote of the hand record that retires id.
func nanopipeQuoted(t *testing.T, id string) []byte {
	t.Helper()
	block, ok := resolveExistingBlock(resolveSplitLines(nanopipeRecords(t)), id)
	if !ok || block == nil {
		t.Fatalf("no hand record for %s", id)
	}
	return resolveQuotedPart(block)
}

func stub(id string) string {
	return "### " + id + "\nStub " + id + ".\n```console\n$ probe " + id + "\nok\n```\nexit: 0\n"
}

func TestNanopipeHandRecordsRoundTrip(t *testing.T) {
	for id, want := range map[string]string{"UI-08": nanopipeUI08Hash, "UI-04": nanopipeUI04Hash} {
		quoted := nanopipeQuoted(t, id)
		original := UnquoteRetired(quoted)
		if !bytes.HasPrefix(original, []byte("### "+id+"\n")) || !bytes.HasSuffix(original, []byte("exit: 0\n")) {
			t.Errorf("%s: unquoted text is not heading through exit:\n%s", id, original)
		}
		if got := RetiredHash(original); got != want {
			t.Errorf("%s: hash %s, hand record says %s", id, got, want)
		}
		if !bytes.Contains(nanopipeRecords(t), []byte("- **Original sha256:** "+want+"\n")) {
			t.Errorf("%s: fixture does not carry hash %s", id, want)
		}
		if back := QuoteRetired(original); !bytes.Equal(back, quoted) {
			t.Errorf("%s: quote(unquote(x)) differs from the hand blockquote:\n%s", id, back)
		}
	}
}

// Put the two retired assertions back as active ones, resolve them with the
// command's own arguments, and the blockquotes and hashes it writes are the
// hand records' byte for byte.
func TestResolveReproducesNanopipeBlockquotes(t *testing.T) {
	ui08 := UnquoteRetired(nanopipeQuoted(t, "UI-08"))
	ui04 := UnquoteRetired(nanopipeQuoted(t, "UI-04"))
	head := "# Contract\n\nIntro.\n\n" + stub("UI-03") + "\n"
	tail := "## Later\n\n" + stub("UI-10") + "\n<!-- note -->\n" + stub("UI-11") + "\n" + stub("UI-14")
	before := head + string(ui04) + "\n" + stub("UI-07") + "\n" + string(ui08) + "\n" + tail
	wantActive := head + stub("UI-07") + "\n" + tail

	out, changed, err := Resolve([]byte(before), ResolveRequest{
		New: "UI-10", Old: "UI-08", By: "owner", Ruling: "one common bar", Date: "2026-11-30",
	})
	if err != nil || !changed {
		t.Fatalf("resolve UI-08: changed=%v err=%v", changed, err)
	}
	out, changed, err = Resolve(out, ResolveRequest{
		New: "UI-10", Old: "UI-04", Parts: []string{"progress"}, Restated: "UI-14",
		By: "owner", Ruling: "one common bar", Date: "2026-11-30",
	})
	if err != nil || !changed {
		t.Fatalf("resolve UI-04: changed=%v err=%v", changed, err)
	}

	want := wantActive + "\n" + RetiredHeading + "\n\n" +
		"### Resolution: UI-08 superseded by UI-10\n" +
		"- **Superseded:** UI-08 (whole).\n" +
		"- **By:** UI-10.\n" +
		"- **Ruling (owner, 2026-11-30):** \"one common bar\".\n" +
		"- **Original sha256:** " + nanopipeUI08Hash + "\n\n" +
		string(nanopipeQuoted(t, "UI-08")) + "\n" +
		"### Resolution: UI-04 superseded in part by UI-10, restated as UI-14\n" +
		"- **Superseded:** UI-04, its `progress` field only.\n" +
		"- **By:** UI-10.\n" +
		"- **Still valid:** every other part, restated in UI-14.\n" +
		"- **Ruling (owner, 2026-11-30):** \"one common bar\".\n" +
		"- **Original sha256:** " + nanopipeUI04Hash + "\n\n" +
		string(nanopipeQuoted(t, "UI-04"))
	if string(out) != want {
		t.Fatalf("output differs.\n--- got ---\n%s\n--- want ---\n%s", out, want)
	}

	as, err := Parse(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range as {
		names = append(names, a.Name)
	}
	if got := strings.Join(names, " "); got != "UI-03 UI-07 UI-10 UI-11 UI-14" {
		t.Errorf("active assertions after resolve: %s", got)
	}
}

// A contract that already holds the hand records keeps them byte for byte
// when a further assertion is retired, and the hand-retired IDs stay retired.
func TestResolvePreservesHandRecords(t *testing.T) {
	src := "# Contract\n\n" + stub("UI-09") + "\n" + stub("UI-10") + "\n" + stub("UI-14") + "\n" + stub("UI-15") + "\n" +
		RetiredHeading + "\n\nRetired assertions are kept word for word.\n\n" + string(nanopipeRecords(t))
	req := ResolveRequest{New: "UI-15", Old: "UI-09", By: "owner", Ruling: "drop it", Date: "2026-12-01"}
	out, changed, err := Resolve([]byte(src), req)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	keep := src[strings.Index(src, RetiredHeading):]
	i := bytes.Index(out, []byte(RetiredHeading))
	if i < 0 || !bytes.HasPrefix(out[i:], []byte(keep)) {
		t.Fatalf("the existing section changed:\n%s", out)
	}
	added := string(out[i+len(keep):])
	if !strings.HasPrefix(added, "\n### Resolution: UI-09 superseded by UI-15\n") || !strings.HasSuffix(added, "> exit: 0\n") {
		t.Errorf("appended record:\n%s", added)
	}
	if want := "# Contract\n\n" + stub("UI-10") + "\n" + stub("UI-14") + "\n" + stub("UI-15") + "\n"; string(out[:i]) != want {
		t.Errorf("active part:\n%s", out[:i])
	}

	// The hand records carry notes the command does not write, so no request
	// reproduces them: a new attempt on UI-08 or UI-04 is a different one.
	for _, r := range []ResolveRequest{
		{New: "UI-10", Old: "UI-08", By: "owner", Ruling: "x", Date: "2026-11-30"},
		{New: "UI-10", Old: "UI-04", Parts: []string{"progress"}, Restated: "UI-14", By: "owner", Ruling: "x", Date: "2026-11-30"},
	} {
		if _, _, err := Resolve(out, r); !errors.Is(err, ErrResolveRefused) || !strings.Contains(err.Error(), "already retired") {
			t.Errorf("%s: want already-retired refusal, got %v", r.Old, err)
		}
	}
}

func TestResolveIdempotent(t *testing.T) {
	src := []byte(stub("A-1") + "\n" + stub("A-2") + "\n" + stub("A-3"))
	whole := ResolveRequest{New: "A-2", Old: "A-1", By: "owner", Ruling: `say "no" to bars`, Date: "2026-11-30"}
	part := ResolveRequest{New: "A-2", Old: "A-1", Parts: []string{"x", "y z"}, Restated: "A-3", By: "owner", Ruling: "r", Date: "2026-11-30"}
	for name, req := range map[string]ResolveRequest{"whole": whole, "part": part} {
		t.Run(name, func(t *testing.T) {
			once, changed, err := Resolve(src, req)
			if err != nil || !changed {
				t.Fatalf("first: changed=%v err=%v", changed, err)
			}
			twice, changed, err := Resolve(once, req)
			if err != nil || changed || !bytes.Equal(once, twice) {
				t.Fatalf("repeat: changed=%v err=%v", changed, err)
			}
			for what, mut := range map[string]func(*ResolveRequest){
				"ruling": func(r *ResolveRequest) { r.Ruling += "!" },
				"by":     func(r *ResolveRequest) { r.By = "manager" },
				"date":   func(r *ResolveRequest) { r.Date = "2026-12-01" },
				"new":    func(r *ResolveRequest) { r.New = "A-3"; r.Restated, r.Parts = "", nil },
			} {
				other := req
				mut(&other)
				if _, _, err := Resolve(once, other); !errors.Is(err, ErrResolveRefused) {
					t.Errorf("different %s: want refusal, got %v", what, err)
				}
			}
		})
	}
	out, _, _ := Resolve(src, part)
	if !bytes.Contains(out, []byte("- **Superseded:** A-1, its `x`, `y z` fields only.\n")) {
		t.Errorf("partial record:\n%s", out)
	}
}

func TestResolveRefusals(t *testing.T) {
	retired := RetiredHeading + "\n\n"
	src := stub("A-1") + "\n" + stub("A-2") + "\n" + stub("A-3")
	ok := ResolveRequest{New: "A-2", Old: "A-1", By: "owner", Ruling: "r", Date: "2026-11-30"}
	cases := []struct {
		name string
		src  string
		mut  func(*ResolveRequest)
		want string
	}{
		{"no by", src, func(r *ResolveRequest) { r.By = "" }, "--by is required"},
		{"blank by", src, func(r *ResolveRequest) { r.By = " \t" }, "--by is required"},
		{"no ruling", src, func(r *ResolveRequest) { r.Ruling = "" }, "--ruling is required"},
		{"blank ruling", src, func(r *ResolveRequest) { r.Ruling = "  " }, "--ruling is required"},
		{"two-line ruling", src, func(r *ResolveRequest) { r.Ruling = "a\nb" }, "single line"},
		{"by with punctuation", src, func(r *ResolveRequest) { r.By = "owner, 2020-01-01):** x" }, "by role"},
		{"no date", src, func(r *ResolveRequest) { r.Date = "" }, "--date is required"},
		{"date order", src, func(r *ResolveRequest) { r.Date = "30-11-2026" }, "YYYY-MM-DD"},
		{"date month", src, func(r *ResolveRequest) { r.Date = "2026-13-01" }, "YYYY-MM-DD"},
		{"date time", src, func(r *ResolveRequest) { r.Date = "2026-11-30T00:00:00Z" }, "YYYY-MM-DD"},
		{"old missing", src, func(r *ResolveRequest) { r.Old = "A-9" }, "A-9 is not an active assertion"},
		{"new missing", src, func(r *ResolveRequest) { r.New = "A-9" }, "A-9 is not an active assertion"},
		{"self", src, func(r *ResolveRequest) { r.New = "A-1" }, "cannot supersede itself"},
		{"part without restatement", src, func(r *ResolveRequest) { r.Parts = []string{"x"} }, "--part needs --restated-as"},
		{"restatement without part", src, func(r *ResolveRequest) { r.Restated = "A-3" }, "give --part"},
		{"restatement missing", src, func(r *ResolveRequest) { r.Parts = []string{"x"}; r.Restated = "A-9" }, "A-9 (--restated-as) is not an active"},
		{"restated as itself", src, func(r *ResolveRequest) { r.Parts = []string{"x"}; r.Restated = "A-1" }, "cannot restate itself"},
		{"empty part", src, func(r *ResolveRequest) { r.Parts = []string{"x", ""}; r.Restated = "A-3" }, "invalid --part"},
		{"duplicate old", src + "\n" + stub("A-1"), nil, "declared 2 times"},
		{"quoted with no record", src[len(stub("A-1"))+1:] + "\n" + retired + string(QuoteRetired([]byte(stub("A-1")))), nil, "already retired"},
		{"section not last", src + "\n" + retired + "## More\n", nil, "not the last section"},
		{"unparsable", "### A-1\nno block\n", nil, "does not parse"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := ok
			if c.mut != nil {
				c.mut(&req)
			}
			out, changed, err := Resolve([]byte(c.src), req)
			if !errors.Is(err, ErrResolveRefused) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want refusal containing %q, got %v", c.want, err)
			}
			if out != nil || changed {
				t.Errorf("a refusal returned a document")
			}
		})
	}
}

func TestResolveTextBoundaries(t *testing.T) {
	ui := "### U-1\nA page.\n```ui\nGET http://x/\n{\"a\":1}\n```\n"
	req := ResolveRequest{New: "A-2", Old: "U-1", By: "owner", Ruling: "r", Date: "2026-11-30"}

	// A ui assertion has no exit: line; its text ends at the closing fence.
	out, _, err := Resolve([]byte(ui+"trailing prose\n\n"+stub("A-2")), req)
	if err != nil {
		t.Fatal(err)
	}
	if want := "trailing prose\n\n" + stub("A-2") + "\n" + RetiredHeading + "\n\n"; !strings.HasPrefix(string(out), want) {
		t.Errorf("active part:\n%s", out)
	}
	if !bytes.HasSuffix(out, QuoteRetired([]byte(ui))) || !bytes.Contains(out, []byte(RetiredHash([]byte(ui)))) {
		t.Errorf("ui text not retired verbatim:\n%s", out)
	}

	// The last line of the file gains the newline the original text ends in.
	req.Old, req.New = "A-1", "A-2"
	last := strings.TrimSuffix(stub("A-1"), "\n")
	out, _, err = Resolve([]byte(stub("A-2")+"\n"+last), req)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(out, QuoteRetired([]byte(stub("A-1")))) || !bytes.Contains(out, []byte(RetiredHash([]byte(stub("A-1"))))) {
		t.Errorf("unterminated last line:\n%s", out)
	}

	// Empty lines and CRLF survive quoting.
	for _, text := range []string{"a\n\n  b\n>c\n> d\n", "a\r\n\r\nb\r\n", "", "no newline"} {
		if got := UnquoteRetired(QuoteRetired([]byte(text))); string(got) != text {
			t.Errorf("round trip of %q gave %q", text, got)
		}
	}
	if got := string(QuoteRetired([]byte("a\n\nb\n"))); got != "> a\n>\n> b\n" {
		t.Errorf("quote: %q", got)
	}
}
