---
id: 5813a99b5b6f
kind: bug
title: 'spec check: a fixture folder named in an assertion should count as referencing the files inside it'
seq: 769
status: todo
priority: p2
labels:
    - spec
created: 2026-11-30T03:33:29.450006Z
---

Found 2026-11-29 writing the Sprint 756 toolbox spec (bashy branch s756-toolbox-spec, examples/toolbox). Assertions pass fixture folders as addresses (toolbox add examples/repos/skill-repo --dry-run), and each folder holds one file (SKILL.md, .mcp.json, README.md). Rule 2 example-unreferenced (spec/check.go:93, assertionsMentionPath / commandMentionsPath at :410) matches only the file path, so the three files are reported as errors although the folder is used. Expected: a file is referenced when an assertion command mentions the file or one of its parent folders below examples/. Generic method fix, not toolbox-specific; regression test: a folder fixture referenced by folder path gives no finding, an unreferenced folder still does.
