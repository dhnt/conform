package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const resolveContract = "# C\n\n### A-1\nOld.\n```console\n$ old\nx\n```\nexit: 0\n\n### A-2\nNew.\n```console\n$ new\ny\n```\nexit: 0\n"

func resolveFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "CONTRACT.md")
	if err := os.WriteFile(p, []byte(resolveContract), 0o640); err != nil {
		t.Fatal(err)
	}
	return p
}

func resolveRun(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(append([]string{"resolve"}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

func TestResolveWritesRecordAndIsIdempotent(t *testing.T) {
	p := resolveFile(t)
	args := []string{p, "A-2", "--supersede", "A-1", "--by=owner", "--ruling", "no more old", "--date", "2026-11-30"}
	code, out, errs := resolveRun(args...)
	if code != 0 || !strings.Contains(out, "retired A-1: superseded by A-2") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	got, _ := os.ReadFile(p)
	want := "# C\n\n### A-2\nNew.\n```console\n$ new\ny\n```\nexit: 0\n\n## Retired assertions\n\n" +
		"### Resolution: A-1 superseded by A-2\n- **Superseded:** A-1 (whole).\n- **By:** A-2.\n" +
		"- **Ruling (owner, 2026-11-30):** \"no more old\".\n" +
		"- **Original sha256:** " + fmt.Sprintf("%x", sha256.Sum256([]byte("### A-1\nOld.\n```console\n$ old\nx\n```\nexit: 0\n"))) + "\n\n" +
		"> ### A-1\n> Old.\n> ```console\n> $ old\n> x\n> ```\n> exit: 0\n"
	if string(got) != want {
		t.Fatalf("file:\n%s", got)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o640 {
		t.Errorf("mode changed to %v", info.Mode().Perm())
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}

	// The retired assertion no longer runs.
	if code, out, _ := func() (int, string, string) {
		var o, e bytes.Buffer
		c := Run([]string{"run", p, "--shell", "true"}, &o, &e)
		return c, o.String(), e.String()
	}(); strings.Contains(out, "A-1") {
		t.Errorf("run still reports A-1 (code %d): %s", code, out)
	}

	code, out, _ = resolveRun(args...)
	again, _ := os.ReadFile(p)
	if code != 0 || !strings.HasPrefix(out, "unchanged A-1") || !bytes.Equal(got, again) {
		t.Fatalf("repeat: code=%d out=%q", code, out)
	}

	args[6] = "a different ruling"
	code, _, errs = resolveRun(args...)
	again, _ = os.ReadFile(p)
	if code != 1 || !strings.Contains(errs, "already retired by a different resolution") || !bytes.Equal(got, again) {
		t.Fatalf("different retry: code=%d err=%q", code, errs)
	}
}

func TestResolvePartial(t *testing.T) {
	p := resolveFile(t)
	if err := os.WriteFile(p, []byte(resolveContract+"\n### A-3\nRest.\n```console\n$ rest\nz\n```\nexit: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs := resolveRun(p, "A-2", "--supersede=A-1", "--part", "bar, eta", "--restated-as", "A-3", "--by", "owner", "--ruling", "r", "--date", "2026-11-30")
	if code != 0 || !strings.Contains(out, "superseded in part by A-2") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	got, _ := os.ReadFile(p)
	for _, want := range []string{
		"### Resolution: A-1 superseded in part by A-2, restated as A-3\n",
		"- **Superseded:** A-1, its `bar`, `eta` fields only.\n",
		"- **Still valid:** every other part, restated in A-3.\n",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestResolveRefusesAndLeavesFileUnchanged(t *testing.T) {
	base := []string{"A-2", "--supersede", "A-1", "--by", "owner", "--ruling", "r", "--date", "2026-11-30"}
	drop := func(flag string) []string {
		var out []string
		for i := 0; i < len(base); i++ {
			if base[i] == flag {
				i++
				continue
			}
			out = append(out, base[i])
		}
		return out
	}
	set := func(flag, val string) []string {
		out := append([]string{}, base...)
		for i := range out {
			if out[i] == flag {
				out[i+1] = val
			}
		}
		return out
	}
	cases := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"without --by", drop("--by"), 2, "--by is required"},
		{"without --ruling", drop("--ruling"), 2, "--ruling is required"},
		{"without --date", drop("--date"), 2, "--date is required"},
		{"without --supersede", drop("--supersede"), 2, "--supersede is required"},
		{"blank --by", set("--by", " "), 1, "--by is required"},
		{"blank --ruling", set("--ruling", ""), 1, "--ruling is required"},
		{"bad date", set("--date", "yesterday"), 1, "YYYY-MM-DD"},
		{"missing old", set("--supersede", "A-7"), 1, "A-7 is not an active assertion"},
		{"missing new", append([]string{"A-7"}, base[1:]...), 1, "A-7 is not an active assertion"},
		{"part without restatement", append(append([]string{}, base...), "--part", "bar"), 1, "--part needs --restated-as"},
		{"unknown flag", append(append([]string{}, base...), "--force"), 2, "unknown flag"},
		{"flag twice", append(append([]string{}, base...), "--by", "other"), 2, "given twice"},
		{"no new id", base[1:], 2, "need CONTRACT.md"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := resolveFile(t)
			code, _, errs := resolveRun(append([]string{p}, c.args...)...)
			if code != c.code || !strings.Contains(errs, c.want) {
				t.Fatalf("code=%d (want %d) err=%q (want %q)", code, c.code, errs, c.want)
			}
			if got, _ := os.ReadFile(p); string(got) != resolveContract {
				t.Errorf("file changed on refusal:\n%s", got)
			}
		})
	}

	if code, _, _ := resolveRun(filepath.Join(t.TempDir(), "none.md"), "A-2", "--supersede", "A-1", "--by", "owner", "--ruling", "r", "--date", "2026-11-30"); code != 2 {
		t.Errorf("missing file: code %d", code)
	}
	if code, out, _ := resolveRun("--help"); code != 0 || !strings.Contains(out, "usage: conform resolve") {
		t.Errorf("help: code %d out %q", code, out)
	}
}
