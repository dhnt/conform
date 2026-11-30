package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dhnt/conform/contract"
	"github.com/dhnt/conform/spec"
)

func writeSupersessionSpec(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"CONTRACT.md": body, "features.yaml": "features: []\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func supersessionAssertion(id, prose, command string) string {
	return fmt.Sprintf("### %s\n%s\n```console\n$ %s\n```\nexit: 0\n", id, prose, command)
}

func TestRunSupersessionResults(t *testing.T) {
	for _, tc := range []struct {
		name, oldCmd, newCmd, oldResult, newResult string
	}{
		{"passing proposal", "exit 1", "true", "CONFLICT A-02 vs A-01", "PASS A-02"},
		{"both fail", "exit 1", "exit 1", "FAIL A-01", "FAIL A-02"},
		{"proposal inconclusive", "exit 1", "sleep 1", "FAIL A-01", "INCONCLUSIVE A-02"},
		{"old inconclusive", "sleep 1", "true", "INCONCLUSIVE A-01", "PASS A-02"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := supersessionAssertion("A-01", "", tc.oldCmd) + "\n" +
				supersessionAssertion("A-02", "Supersedes: A-01 [progress]", tc.newCmd) + "\n" +
				supersessionAssertion("A-03", "", "exit 1")
			dir := writeSupersessionSpec(t, body)
			args := []string{"run", filepath.Join(dir, "CONTRACT.md"), "--timeout=250ms", "--kill-strays"}
			var out, stderr bytes.Buffer
			if code := Run(args, &out, &stderr); code != 1 {
				t.Fatalf("code=%d out=%q stderr=%q", code, &out, &stderr)
			}
			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			for i, prefix := range []string{tc.oldResult, tc.newResult, "FAIL A-03"} {
				if len(lines) <= i || !strings.HasPrefix(lines[i], prefix) {
					t.Fatalf("wanted %q at line %d, got %q", prefix, i+1, &out)
				}
			}
			if strings.HasPrefix(tc.oldResult, "CONFLICT") {
				out.Reset()
				if code := Run(append(args, "--json"), &out, &stderr); code != 1 {
					t.Fatalf("JSON exit=%d want 1", code)
				}
				var results []contract.DocumentResult
				if err := json.Unmarshal(out.Bytes(), &results); err != nil {
					t.Fatal(err)
				}
				old := results[0]
				if old.Name != "A-01" || old.Status != contract.CONFLICT || strings.Join(old.SupersededBy, ",") != "A-02" || !strings.Contains(old.Detail, "exit 1") {
					t.Fatalf("bad JSON conflict: %+v", old)
				}
			}
		})
	}
}

func TestSpecCheckSupersession(t *testing.T) {
	original := supersessionAssertion("A-01", "Original text.  \n\nA second line.", "touch retired; exit 1")
	quoted := "> " + strings.ReplaceAll(strings.TrimSuffix(original, "\n"), "\n", "\n> ") + "\n"
	quoted = strings.ReplaceAll(quoted, "\n> \n", "\n>\n")
	record := fmt.Sprintf(`## Retired assertions

### Resolution: A-01 superseded by A-02 and A-03
- **Superseded:** A-01 (whole).
- **By:** A-02 and A-03.
- **Ruling (owner, 2026-11-30):** "Use the replacements".
- **Original sha256:** %x

%s`, sha256.Sum256([]byte(original)), quoted)

	for _, tc := range []struct {
		name, secondReplacement, want string
	}{
		{"pass", "true", ""},
		{"replacement fails", "exit 1", "replacement assertion must pass; got FAIL"},
		{"replacement inconclusive", "sleep 1", "replacement assertion must pass; got INCONCLUSIVE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "## Rules\n\n" + supersessionAssertion("A-02", "Supersedes: A-01", "test -f reset && touch active") + "\n" +
				supersessionAssertion("A-03", "", tc.secondReplacement) + "\n" + record
			dir := writeSupersessionSpec(t, body)
			args := []string{"spec", "check", dir}
			var out, stderr bytes.Buffer
			if code := Run(args, &out, &stderr); code != 0 {
				t.Fatalf("static code=%d out=%q stderr=%q", code, &out, &stderr)
			}
			if code := Run(append(args, "--dir", dir, "--reset-cmd", "touch reset"), &out, &stderr); code != 2 {
				t.Fatalf("execution flags without --run exit=%d want 2", code)
			}
			for _, name := range []string{"active", "reset", "retired"} {
				if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
					t.Fatalf("static check touched %s: %v", name, err)
				}
			}
			out.Reset()
			stderr.Reset()
			wantCode := 0
			if tc.want != "" {
				wantCode = 1
			}
			if code := Run(append(args, "--json", "--dir", dir, "--reset-cmd", "touch reset", "--run", "--timeout=250ms", "--kill-strays"), &out, &stderr); code != wantCode {
				t.Fatalf("runtime code=%d want %d out=%q stderr=%q", code, wantCode, &out, &stderr)
			}
			var findings []spec.Finding
			if err := json.Unmarshal(out.Bytes(), &findings); err != nil {
				t.Fatal(err)
			}
			for _, f := range findings {
				if f.Severity == "error" && (f.Subject != "A-03" || tc.want == "" || !strings.Contains(f.Message, tc.want)) {
					t.Fatalf("unexpected finding %+v", f)
				}
			}
			if tc.want != "" && !strings.Contains(out.String(), tc.want) {
				t.Fatalf("wanted %q in %s", tc.want, &out)
			}
			if _, err := os.Stat(filepath.Join(dir, "active")); err != nil {
				t.Fatalf("runtime check did not execute active assertion: %v", err)
			}
			if _, err := os.Stat(filepath.Join(dir, "retired")); !os.IsNotExist(err) {
				t.Fatalf("runtime check ran retired assertion: %v", err)
			}
		})
	}

	t.Run("static unresolved", func(t *testing.T) {
		dir := writeSupersessionSpec(t, supersessionAssertion("A-01", "", "exit 1")+"\n"+
			supersessionAssertion("A-02", "Supersedes: A-01", "true"))
		var out, stderr bytes.Buffer
		if code := Run([]string{"spec", "check", dir}, &out, &stderr); code != 1 || !strings.Contains(out.String(), "unresolved Supersedes: A-01") {
			t.Fatalf("code=%d out=%q stderr=%q", code, &out, &stderr)
		}
	})

	t.Run("static checks nanopipe records", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("..", "contract", "testdata", "nanopipe-ui", "CONTRACT.md"))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, old, replacement, want string
		}{
			{name: "unchanged"},
			{"tampered", "> A circle shows", "> A stage shows", "does not match unquoted text"},
			{"missing restatement", "### UI-14", "### UI-15", "Still valid names UI-14"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := writeSupersessionSpec(t, strings.Replace(string(raw), tc.old, tc.replacement, 1))
				var out, stderr bytes.Buffer
				wantCode := 0
				if tc.want != "" {
					wantCode = 1
				}
				if code := Run([]string{"spec", "check", dir}, &out, &stderr); code != wantCode || !strings.Contains(out.String(), tc.want) {
					t.Fatalf("code=%d want %d out=%q stderr=%q", code, wantCode, &out, &stderr)
				}
			})
		}
	})

	t.Run("run skips retired", func(t *testing.T) {
		dir := writeSupersessionSpec(t, supersessionAssertion("A-02", "", "true")+"\n"+
			supersessionAssertion("A-03", "", "true")+"\n"+record)
		var out, stderr bytes.Buffer
		if code := Run([]string{"run", filepath.Join(dir, "CONTRACT.md"), "--dir", dir}, &out, &stderr); code != 0 || strings.Contains(out.String(), "A-01") {
			t.Fatalf("code=%d out=%q stderr=%q", code, &out, &stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, "retired")); !os.IsNotExist(err) {
			t.Fatalf("ran retired assertion: %v", err)
		}
	})
}
