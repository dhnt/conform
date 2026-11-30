package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/dhnt/conform/spec"
)

const specUsage = `usage: conform spec <command> [args]

commands:
  check     check soundness of a spec folder
`

const specCheckUsage = `usage: conform spec check DIR [--json] [--run [execution flags]]

flags:
  --json         emit findings as a JSON array
  --run          execute the active assertions in addition to static checks

execution flags (require --run):
` + executionFlags

func runSpec(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintf(stderr, "conform spec: missing subcommand\n%s", specUsage)
		return 2
	}
	switch args[0] {
	case "check":
		return runSpecCheck(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, specUsage)
		return 0
	default:
		fmt.Fprintf(stderr, "conform spec: unknown command %q\n%s", args[0], specUsage)
		return 2
	}
}

func runSpecCheck(args []string, stdout, stderr io.Writer) int {
	opts, err := parseExecutionArgs(args, true)
	if errors.Is(err, errHelp) {
		fmt.Fprint(stdout, specCheckUsage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "conform spec check: %v\n%s", err, specCheckUsage)
		return 2
	}

	var findings []spec.Finding
	if opts.checkRun {
		findings, err = spec.CheckRun(opts.contractPath, opts.env())
	} else {
		findings, err = spec.Check(opts.contractPath)
	}
	if err != nil {
		fmt.Fprintf(stderr, "conform spec check: %v\n", err)
		return 2
	}
	if findings == nil {
		findings = []spec.Finding{}
	}

	if opts.jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(findings); err != nil {
			fmt.Fprintf(stderr, "conform spec check: encode json: %v\n", err)
			return 2
		}
	} else {
		for _, f := range findings {
			if f.Severity == "warning" {
				fmt.Fprint(stdout, "warning: ")
			}
			fmt.Fprintf(stdout, "%s %s: %s\n", f.Rule, f.Subject, singleLine(f.Message))
		}
	}

	for _, f := range findings {
		if f.Severity == "error" {
			return 1
		}
	}
	return 0
}
