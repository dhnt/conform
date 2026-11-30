package contract_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/dhnt/conform/contract"
)

func TestNanopipeResolutionRecords(t *testing.T) {
	src, err := os.ReadFile("testdata/nanopipe-ui/CONTRACT.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, old, replacement, want string
	}{
		{name: "original"},
		{"tampered text", "> A circle shows", "> A row shows", "does not match unquoted text"},
		{"missing hash", "- **Original sha256:** b565df19e6f751b2f6964f6fb7b84c877694ed4d11704d1d11e00cbcd757a071\n", "", "missing Original sha256"},
		{"uppercase hash", "b565df19", "B565df19", "64 lowercase hex digits"},
		{"missing superseded", "- **Superseded:** UI-08 (whole).\n", "", "missing Superseded"},
		{"fields out of order", "- **Superseded:** UI-08 (whole).\n- **By:** UI-10 (no per-circle bars; a ring on the active stage) and UI-11 (one common bar).", "- **By:** UI-10 and UI-11.\n- **Superseded:** UI-08 (whole).", "Superseded is out of order"},
		{"missing by", "- **By:** UI-10.\n", "", "missing By"},
		{"missing ruling", "- **Ruling:** as for UI-08 above.\n", "", "missing Ruling"},
		{"missing restatement", "- **Still valid:** every other field, restated word for word in UI-14, so no coverage is lost.\n", "", "Still valid must name"},
		{"unknown second replacement", "and UI-11 (one common bar)", "and UI-99 (one common bar)", "By names UI-99"},
		{"unknown second restatement", "in UI-14, so no coverage is lost", "in UI-14 and UI-99, so no coverage is lost", "Still valid names UI-99"},
		{"restatement is retired", "in UI-14, so no coverage is lost", "in UI-08, so no coverage is lost", "Still valid names UI-08"},
		{"invalid inherited ruling", "as for UI-08 above.", "as for UI-99 above.", "valid earlier resolution record"},
		{"self inherited ruling", "as for UI-08 above.", "as for UI-04 above.", "valid earlier resolution record"},
		{"forward inherited ruling", "- **Ruling (owner, 2026-11-30):**", "- **Ruling:** as for UI-04 above.\n- **Ruling note:**", "valid earlier resolution record"},
		{"invalid date", "Ruling (owner, 2026-11-30)", "Ruling (owner, 2026-11-31)", "invalid Ruling date"},
		{"wrong quoted ID", "> ### UI-08", "> ### UI-18", "headed ### UI-08"},
		{"replacement declaration resolved", "### UI-10\n", "### UI-10\nSupersedes: UI-08\nSupersedes: UI-04 [progress]\n", ""},
		{"declaration by someone else stays unresolved", "### UI-13\n", "### UI-13\nSupersedes: UI-08\n", "unresolved Supersedes: UI-08"},
		{"unknown declaration", "### UI-13\n", "### UI-13\nSupersedes: UI-99\n", "unknown assertion UI-99"},
		{"malformed field list", "### UI-13\n", "### UI-13\nSupersedes: UI-08 [,progress]\n", "invalid Supersedes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := string(src)
			if tc.old != "" {
				if !strings.Contains(input, tc.old) {
					t.Fatalf("fixture lacks %q", tc.old)
				}
				input = strings.Replace(input, tc.old, tc.replacement, 1)
			}
			doc, err := contract.ParseDocument(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			if tc.want != "" {
				if !slices.ContainsFunc(doc.Issues, func(issue contract.ResolutionIssue) bool {
					return strings.Contains(issue.Message, tc.want)
				}) {
					t.Fatalf("expected %q in %+v", tc.want, doc.Issues)
				}
				return
			}
			if len(doc.Issues) != 0 {
				t.Fatalf("unexpected resolution findings: %+v", doc.Issues)
			}
			for _, a := range doc.Assertions {
				if a.Name == "UI-04" || a.Name == "UI-08" {
					t.Fatalf("retired assertion was parsed as active: %s", a.Name)
				}
			}
			for _, id := range []string{"UI-10", "UI-11"} {
				if !doc.IsReplacement(id) {
					t.Errorf("missing replacement %s", id)
				}
			}
			if doc.IsReplacement("UI-14") {
				t.Errorf("restatement UI-14 counted as a replacement")
			}
		})
	}
}
