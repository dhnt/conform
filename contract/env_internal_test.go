package contract

import (
	"os"
	"strings"
	"testing"
)

func TestBuildProcessEnvWindowsPathIsCaseInsensitive(t *testing.T) {
	base := []string{`SystemRoot=C:\Windows`, `Path=C:\old\bin;C:\Windows`, "FOO=1"}
	got := buildProcessEnvFor("windows", base, []string{"foo=2"}, `C:\cand`)

	var paths []string
	for _, kv := range got {
		k, _, _ := strings.Cut(kv, "=")
		if strings.EqualFold(k, "PATH") {
			paths = append(paths, kv)
		}
	}
	want := `Path=C:\cand;C:\old\bin;C:\Windows`
	if len(paths) != 1 || paths[0] != want {
		t.Fatalf("PATH entries = %q, want exactly [%q]", paths, want)
	}
	if got[1] != want {
		t.Errorf("Path moved: env = %q", got)
	}
	if got[2] != "FOO=2" || len(got) != 3 {
		t.Errorf("extra should override case-insensitively keeping the original name: env = %q", got)
	}

	// No path variable at all: one is created.
	got = buildProcessEnvFor("windows", []string{"A=1"}, nil, `C:\cand`)
	if len(got) != 2 || got[1] != `PATH=C:\cand` {
		t.Errorf("missing path: env = %q", got)
	}
}

func TestBuildProcessEnvOtherOSStaysCaseSensitive(t *testing.T) {
	sep := string(os.PathListSeparator)
	got := buildProcessEnvFor("linux", []string{"Path=/p", "PATH=/usr/bin", "foo=1"}, []string{"FOO=2"}, "/cand")
	want := []string{"Path=/p", "PATH=/cand" + sep + "/usr/bin", "foo=1", "FOO=2"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("env = %q, want %q", got, want)
	}
}
