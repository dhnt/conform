package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/dhnt/conform/contract"
)

const resolveUsage = `usage: conform resolve CONTRACT.md NEW --supersede ID [--part FIELD,...] [--restated-as ID] --by APPROVER --ruling QUOTE --date YYYY-MM-DD

Retire assertion ID, superseded by the active assertion NEW: move it word for
word into "## Retired assertions" under a resolution record with its SHA-256.
The command records the spec owner's ruling; it does not make one.

flags:
  --supersede ID     the assertion to retire
  --part FIELD,...   supersede only these declared parts (needs --restated-as)
  --restated-as ID   the active assertion restating the parts that still hold
  --by APPROVER      who ruled, by role (for example: owner)
  --ruling QUOTE     the owner's words, quoted in the record unchanged
  --date YYYY-MM-DD  the date of the ruling

A repeat of a recorded resolution changes nothing and exits 0. A refused
request exits 1 and leaves the file unchanged.
`

func runResolve(args []string, stdout, stderr io.Writer) int {
	path, req, err := parseResolveArgs(args)
	if errors.Is(err, errHelp) {
		fmt.Fprint(stdout, resolveUsage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "conform resolve: %v\n%s", err, resolveUsage)
		return 2
	}

	info, err := os.Stat(path)
	if err != nil {
		fmt.Fprintf(stderr, "conform resolve: %v\n", err)
		return 2
	}
	src, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(stderr, "conform resolve: %v\n", err)
		return 2
	}

	out, changed, err := contract.Resolve(src, req)
	if err != nil {
		fmt.Fprintf(stderr, "conform resolve: %v; %s is unchanged\n", err, path)
		if errors.Is(err, contract.ErrResolveRefused) {
			return 1
		}
		return 2
	}
	if !changed {
		fmt.Fprintf(stdout, "unchanged %s: already superseded by %s with this ruling\n", req.Old, req.New)
		return 0
	}
	if err := writeFileAtomic(path, out, info.Mode().Perm()); err != nil {
		fmt.Fprintf(stderr, "conform resolve: %v\n", err)
		return 2
	}
	how := "superseded by"
	if len(req.Parts) > 0 {
		how = "superseded in part by"
	}
	fmt.Fprintf(stdout, "retired %s: %s %s\n", req.Old, how, req.New)
	return 0
}

func parseResolveArgs(args []string) (string, contract.ResolveRequest, error) {
	var req contract.ResolveRequest
	var pos []string
	seen := map[string]bool{}
	flagsDone := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if flagsDone || arg == "-" || !strings.HasPrefix(arg, "-") {
			pos = append(pos, arg)
			continue
		}
		if arg == "--" {
			flagsDone = true
			continue
		}
		name, val, hasVal := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch name {
		case "h", "help":
			return "", req, errHelp
		case "supersede", "part", "restated-as", "by", "ruling", "date":
		default:
			return "", req, fmt.Errorf("unknown flag %q", arg)
		}
		if seen[name] {
			return "", req, fmt.Errorf("flag --%s given twice", name)
		}
		seen[name] = true
		if !hasVal {
			if i+1 >= len(args) {
				return "", req, fmt.Errorf("flag --%s requires a value", name)
			}
			i++
			val = args[i]
		}
		switch name {
		case "supersede":
			req.Old = val
		case "part":
			for _, p := range strings.Split(val, ",") {
				req.Parts = append(req.Parts, strings.TrimSpace(p))
			}
		case "restated-as":
			req.Restated = val
		case "by":
			req.By = val
		case "ruling":
			req.Ruling = val
		case "date":
			req.Date = val
		}
	}

	if len(pos) < 2 {
		return "", req, errors.New("need CONTRACT.md and the new assertion's ID")
	}
	if len(pos) > 2 {
		return "", req, fmt.Errorf("unexpected extra argument %q", pos[2])
	}
	req.New = pos[1]
	for _, name := range []string{"supersede", "by", "ruling", "date"} {
		if !seen[name] {
			return "", req, fmt.Errorf("flag --%s is required", name)
		}
	}
	return pos[0], req, nil
}

// writeFileAtomic replaces path with data through a temporary file in the
// same directory, so a failed write never leaves a half-written contract.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
