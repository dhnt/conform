---
id: 5813a99b5b6f
kind: bug
title: 'spec check: a fixture folder named in an assertion should count as referencing the files inside it'
seq: 769
status: done
priority: p2
labels:
    - spec
created: 2026-11-30T03:33:29.450006Z
weave: 1
assignee: claude-fable5.2
sprint: 756
sprint_id: 7890e2f6-a70b-5111-9008-9ca57a43d8eb
sprint_title: 'bashy front door: any popular MCP server, skill or tool through one toolbox'
closed: 2026-11-30T04:01:26.424382Z
resolution: fixed
closed_by: claude-fable5.2-a
---

BRIEF (conductor, 2026-11-29): fix rule 2 example-unreferenced in spec/check.go so that a file under examples/ counts as referenced when an assertion command mentions the file OR one of its parent folders below examples/ (path-boundary match, so examples/repos/x does not match examples/repos/xy). Add regression tests in spec/: a folder fixture referenced by folder path gives no finding; an unreferenced folder still gives one; a sibling prefix does not count. Verify: GOWORK=off go test ./spec/... ; then bashy conform spec check on bashy examples/toolbox reports nothing (build conform with GOWORK=off go run ./cmd/conform spec check PATH). Commit in conform only, trailers Sprint: #756, Story: #<seq of this story>, Story-ID: 5813a99b5b6f, Agent: <binding>.

Found 2026-11-29 writing the Sprint 756 toolbox spec (bashy branch s756-toolbox-spec, examples/toolbox). Assertions pass fixture folders as addresses (toolbox add examples/repos/skill-repo --dry-run), and each folder holds one file (SKILL.md, .mcp.json, README.md). Rule 2 example-unreferenced (spec/check.go:93, assertionsMentionPath / commandMentionsPath at :410) matches only the file path, so the three files are reported as errors although the folder is used. Expected: a file is referenced when an assertion command mentions the file or one of its parent folders below examples/. Generic method fix, not toolbox-specific; regression test: a folder fixture referenced by folder path gives no finding, an unreferenced folder still does.
