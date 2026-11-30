package spec

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestCheckFormSpecV1(t *testing.T) {
	findings, err := Check(filepath.Join("testdata", "form-spec-v1"))
	if err != nil {
		t.Fatalf("Check(form-spec-v1): %v", err)
	}
	want := [][2]string{
		{"closed-undeclared", "CONTRACT.md"},
		{"example-unreferenced", "examples/contact.yaml"},
		{"flag-undefined", "--fields"},
		{"lifecycle-missing", "dag.md"},
	}
	if len(findings) != len(want) {
		t.Fatalf("got %d findings, want %d: %+v", len(findings), len(want), findings)
	}
	for i, w := range want {
		if findings[i].Rule != w[0] || findings[i].Subject != w[1] {
			t.Errorf("finding[%d] = (%q, %q), want (%q, %q)", i, findings[i].Rule, findings[i].Subject, w[0], w[1])
		}
		if findings[i].Message == "" {
			t.Errorf("finding[%d] has empty message", i)
		}
	}

	// Verify closed-undeclared lists the exact closed assertions in form-spec-v1.
	closedMsg := findings[0].Message
	for _, name := range []string{"F-01", "F-02", "F-03", "F-04", "F-07"} {
		if !strings.Contains(closedMsg, name) {
			t.Errorf("closed-undeclared message %q missing assertion %s", closedMsg, name)
		}
	}
	for _, openOrOther := range []string{"F-05", "F-06", "F-08", "F-09", "U-01"} {
		if strings.Contains(closedMsg, openOrOther) {
			t.Errorf("closed-undeclared message %q unexpectedly lists %s", closedMsg, openOrOther)
		}
	}
}

func TestCheckFormSpecV2(t *testing.T) {
	findings, err := Check(filepath.Join("testdata", "form-spec-v2"))
	if err != nil {
		t.Fatalf("Check(form-spec-v2): %v", err)
	}
	if len(findings) != 2 || findings[0].Rule != "lifecycle-missing" || findings[1].Rule != "rule-by-example" || findings[1].Subject != "CONTRACT.md:24" {
		t.Fatalf("got %+v, want rule-by-example on the secret-name rule", findings)
	}
}

func TestCheckFormSpecV3(t *testing.T) {
	findings, err := Check(filepath.Join("testdata", "form-spec-v3"))
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Rule != "lifecycle-missing" || findings[0].Subject != "dag.md" || findings[0].Severity != "warning" {
		t.Fatalf("got %+v, want one lifecycle-missing warning for dag.md", findings)
	}
}

func writeSpecDir(t *testing.T, contractMD, featuresYAML string, examples map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	dag, err := os.ReadFile(filepath.Join("testdata", "form-spec-v4", "dag.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dag.md"), dag, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CONTRACT.md"), []byte(contractMD), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "features.yaml"), []byte(featuresYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	for rel, content := range examples {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRuleFeatureNoAcceptance(t *testing.T) {
	contractMD := "# Contract\n\nObjects without `\"...\":\"...\"` are closed.\n\n### A-01\nRun.\n```console\n$ app ping\nok\n```\nexit: 0\n"
	featuresYAML := strings.Join([]string{
		"- id: missing-block",
		"  status: verified",
		"  intent: No acceptance key at all.",
		"- id: empty-list",
		"  status: draft",
		"  acceptance: []",
		"- id: empty-section",
		"  status: verified",
		"  acceptance:",
		"- id: tbd-ok",
		"  status: tbd",
		"  intent: TBD features may omit acceptance.",
		"- id: verified-ok",
		"  status: verified",
		"  acceptance:",
		"    - app ping => ok",
		"",
	}, "\n")

	dir := writeSpecDir(t, contractMD, featuresYAML, nil)
	findings, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	wantSubjects := []string{"empty-list", "empty-section", "missing-block"}
	if len(findings) != len(wantSubjects) {
		t.Fatalf("got %+v, want subjects %v", findings, wantSubjects)
	}
	for i, sub := range wantSubjects {
		if findings[i].Rule != "feature-no-acceptance" || findings[i].Subject != sub {
			t.Errorf("finding[%d] = %+v, want feature-no-acceptance %s", i, findings[i], sub)
		}
	}
}

func TestRuleExampleUnreferenced(t *testing.T) {
	contractMD := strings.Join([]string{
		"# Contract",
		"",
		"Rules mention examples/orphan.yaml only in prose, not in a command.",
		"",
		"### A-01",
		"Uses examples/used.json (and prose mentions examples/orphan.yaml).",
		"```console",
		"$ app load examples/used.json",
		"ok",
		"```",
		"exit: 0",
		"",
	}, "\n")
	featuresYAML := "- id: load\n  status: verified\n  acceptance:\n    - app load examples/used.json => ok\n"
	examples := map[string]string{
		"examples/used.json":   "{}",
		"examples/orphan.yaml": "title: orphan\n",
	}

	dir := writeSpecDir(t, contractMD, featuresYAML, examples)
	findings, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Rule != "example-unreferenced" || findings[0].Subject != "examples/orphan.yaml" {
		t.Fatalf("got %+v, want single example-unreferenced examples/orphan.yaml", findings)
	}
}

func TestRuleExampleUnreferencedFolder(t *testing.T) {
	contractMD := strings.Join([]string{
		"# Contract",
		"",
		"### A-01",
		"Fixture folders are passed as addresses.",
		"```console",
		"$ app add examples/repos/skill --dry-run",
		"$ app add ./examples/repos/slash/",
		"$ app add examples/repos/prefix-long",
		"$ app add examples/deep",
		"$ app show examples/repos/partial/used.md",
		"ok",
		"```",
		"exit: 0",
		"",
	}, "\n")
	featuresYAML := "- id: add\n  status: verified\n  acceptance:\n    - app add examples/repos/skill => ok\n"
	examples := map[string]string{
		// Referenced by folder path: no finding.
		"examples/repos/skill/SKILL.md": "skill\n",
		// Referenced by folder path with ./ prefix and trailing slash.
		"examples/repos/slash/README.md": "readme\n",
		// Referenced through a higher parent folder below examples/.
		"examples/deep/a/b/file.txt":        "deep\n",
		"examples/repos/prefix-long/x.json": "{}",
		// Sibling prefix of a referenced folder: does not count.
		"examples/repos/prefix/x.json": "{}",
		// Folder never mentioned: still a finding.
		"examples/repos/orphan/.mcp.json": "{}",
		// Naming one file in a folder does not reference its siblings.
		"examples/repos/partial/used.md":   "used\n",
		"examples/repos/partial/unused.md": "unused\n",
	}

	dir := writeSpecDir(t, contractMD, featuresYAML, examples)
	findings, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"examples/repos/orphan/.mcp.json",
		"examples/repos/partial/unused.md",
		"examples/repos/prefix/x.json",
	}
	var got []string
	for _, f := range findings {
		if f.Rule != "example-unreferenced" {
			t.Errorf("unexpected finding %+v", f)
			continue
		}
		got = append(got, f.Subject)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("example-unreferenced subjects = %v, want %v (findings %+v)", got, want, findings)
	}
}

func TestRuleFlagUndefined(t *testing.T) {
	contractMD := strings.Join([]string{
		"# Contract",
		"",
		"- `--json` emits JSON; `--format-long` is a different flag name; objects without `\"...\":\"...\"` are closed.",
		"",
		"### A-01",
		"Prose inside an assertion mentions `--format`.",
		"```console",
		"$ app add --format compact --only-two \"--quoted\" --json",
		"{\"ok\":true}",
		"```",
		"exit: 0",
		"",
		"### A-02",
		"List items.",
		"```console",
		"$ app list --format=compact --only-two '--quoted' --json",
		"{\"ok\":true}",
		"```",
		"exit: 0",
		"",
		"### A-03",
		"Show item.",
		"```console",
		"$ app show --format compact \"--quoted\" --json",
		"{\"ok\":true}",
		"```",
		"exit: 0",
		"",
	}, "\n")
	featuresYAML := "- id: core\n  status: verified\n  acceptance:\n    - app list => ok\n"

	dir := writeSpecDir(t, contractMD, featuresYAML, nil)
	findings, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Rule != "flag-undefined" || findings[0].Subject != "--format" {
		t.Fatalf("got %+v, want single flag-undefined --format", findings)
	}
}

func TestRuleClosedUndeclared(t *testing.T) {
	featuresYAML := "- id: core\n  status: verified\n  acceptance:\n    - app get => ok\n"

	// Word boundary check: "close" and "enclosed" are not the word "closed".
	undeclaredMD := strings.Join([]string{
		"# Contract",
		"",
		"- `--json` compares JSON; close_at and enclosed do not declare object openness.",
		"",
		"### A-01",
		"Closed output.",
		"```console",
		"$ app get --json",
		"{\"ok\":true}",
		"```",
		"exit: 0",
		"",
		"### A-02",
		"Open output (prose says closed here inside the assertion section, not rules text).",
		"```console",
		"$ app info --json",
		"{\"ok\":true,\"...\":\"...\"}",
		"```",
		"exit: 0",
		"",
	}, "\n")

	dir := writeSpecDir(t, undeclaredMD, featuresYAML, nil)
	findings, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 || findings[0].Rule != "closed-undeclared" || findings[0].Subject != "CONTRACT.md" {
		t.Fatalf("got %+v, want single closed-undeclared CONTRACT.md", findings)
	}
	if !strings.Contains(findings[0].Message, "A-01") || strings.Contains(findings[0].Message, "A-02") {
		t.Errorf("unexpected closed-undeclared message: %q", findings[0].Message)
	}

	// Declaring "Closed" (case-insensitive) in a trailing non-assertion section clears the finding.
	declaredMD := undeclaredMD + "\n## Notes\nObjects without the open marker are Closed.\n"
	dir2 := writeSpecDir(t, declaredMD, featuresYAML, nil)
	findings2, err := Check(dir2)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings2) != 0 {
		t.Fatalf("got %+v, want no findings when Closed is in rules text", findings2)
	}
}

func TestRuleEnvelopeKeyMissing(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Contract\n\n- `--json` outputs are closed unless marked with `\"...\":\"...\"`.\n\n")
	for i := 1; i <= 9; i++ {
		status := "pending"
		if i == 9 {
			status = "done"
		}
		fmt.Fprintf(&b, "### A-%02d\nStep %d.\n```console\n$ app step%d --json\n{\"id\":\"{ID}\",\"schema_version\":\"app-v1\",\"status\":%q}\n```\nexit: 0\n\n", i, i, i, status)
	}
	// A-10 omits schema_version (9/10 = 90% carry "app-v1") and also omits id/status.
	b.WriteString("### A-10\nStep 10.\n```console\n$ app step10 --json\n{\"ok\":true}\n```\nexit: 0\n")

	featuresYAML := "- id: core\n  status: verified\n  acceptance:\n    - app step1 --json => ok\n"
	dir := writeSpecDir(t, b.String(), featuresYAML, nil)
	findings, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("got %+v, want 1 finding", findings)
	}
	if findings[0].Rule != "envelope-key-missing" || findings[0].Subject != "schema_version" {
		t.Fatalf("got %+v, want envelope-key-missing schema_version", findings[0])
	}
	if !strings.Contains(findings[0].Message, "A-10") {
		t.Errorf("message %q does not list missing assertion A-10", findings[0].Message)
	}
}

func TestCheckUnreadableOrInvalidInputs(t *testing.T) {
	if _, err := Check(""); err == nil {
		t.Error("Check(\"\") = nil, want error")
	}
	if _, err := Check(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("Check(missing) = nil, want error")
	}

	// Missing features.yaml.
	dirNoFeatures := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirNoFeatures, "CONTRACT.md"), []byte("### A-01\nOk.\n```console\n$ app ok\n```\nexit: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(dirNoFeatures); err == nil {
		t.Error("Check(missing features.yaml) = nil, want error")
	}

	// Malformed CONTRACT.md.
	dirBadContract := writeSpecDir(t, "### A-01\nmissing fence\n", "- id: x\n  status: tbd\n", nil)
	if _, err := Check(dirBadContract); err == nil {
		t.Error("Check(bad CONTRACT.md) = nil, want error")
	}
}

func TestRuleByExample(t *testing.T) {
	for _, tc := range []struct{ line, match string }{
		{"Names (`api_key`, `db_password`, ...)", ", ...)"},
		{"Letters (A, B, …)", ", …)"},
		{"Accept letters, ETC.", "ETC."},
		{"Use letters AND SO ON.", "AND SO ON"},
		{"JSON markers: `{\"...\": \"...\", \"key\": \"...\"}`", ""},
		{"Literal `\"...\"` or `call(\"a\", ...)`.", ""},
		{"Literal `call(\"a\", ...)` and so on.", "and so on"},
		{"Examples such as apples and pears, e.g. Anjou.", ""},
		{"netc. and so only", ""},
	} {
		t.Run(tc.line, func(t *testing.T) {
			md := "### A-01\nExamples, etc.\n```console\n$ echo ok\nok\n```\nexit: 0\n" +
				"## Rules\n````text\n```\nA, B, etc.\n````\n" + tc.line + "\n"
			dir := writeSpecDir(t, md, "- id: letters\n  status: tbd\n", nil)
			findings, err := Check(dir)
			if err != nil {
				t.Fatal(err)
			}
			if tc.match == "" {
				if len(findings) != 0 {
					t.Fatalf("unexpected findings: %+v", findings)
				}
				return
			}
			want := Finding{Severity: "error", Rule: "rule-by-example", Subject: "CONTRACT.md:13", Message: fmt.Sprintf("%q: define the set (the decision rule) and give boundary examples", tc.match)}
			if len(findings) != 1 || findings[0] != want {
				t.Fatalf("got %+v, want %+v", findings, want)
			}
		})
	}
}

func TestLifecycleRules(t *testing.T) {
	for _, tc := range []struct{ name, heading, metadata, rule, subject, message string }{
		{"missing step", "### demo", "Effects: read\nBand: L1 reviewed", "lifecycle-step-missing", "run", ""},
		{"missing effects", "### run", "Band: none", "lifecycle-effects-missing", "run", ""},
		{"missing band", "### run", "Effects: read", "lifecycle-band-missing", "run", ""},
		{"invalid band", "### run", "Effects: read\nBand: L6 guess", "lifecycle-band-missing", "run", "L6 guess"},
		{"extra step", "### run\nEffects: read\nBand: L5 reviewed\n### show", "Effects: read\nBand: none extra", "lifecycle-band-missing", "show", "none extra"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dag := "## Tasks\n"
			for _, step := range []string{"source", "build", "test", "install"} {
				dag += "### " + step + "\nEffects: read\nBand: unmeasured\n~~~sh\ntrue\n~~~\n"
			}
			dag += tc.heading + "\n" + tc.metadata + "\n~~~~sh\n~~~\n### run\nEffects: read\nBand: L2\n~~~~\nBand: L4\nEffects: read\n## Notes\n### run\n"
			got := checkLifecycle(dag)
			if len(got) != 1 || got[0].Rule != tc.rule || got[0].Subject != tc.subject || got[0].Severity != "error" || !strings.Contains(got[0].Message, tc.message) {
				t.Fatalf("got %+v, want %s %s with message containing %q", got, tc.rule, tc.subject, tc.message)
			}
		})
	}
}
