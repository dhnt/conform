---
id: 67d2fd14bde3
kind: bug
title: 'run: on Windows, --path is lost because PATH is looked up case-sensitively (the variable is Path)'
seq: 770
status: done
priority: p1
labels:
    - windows
created: 2026-11-30T08:45:30.721091Z
weave: 2
assignee: claude-fable5.2
sprint: 756
sprint_id: 7890e2f6-a70b-5111-9008-9ca57a43d8eb
sprint_title: 'bashy front door: any popular MCP server, skill or tool through one toolbox'
closed: 2026-11-30T08:46:57.023837Z
resolution: fixed
closed_by: claude-fable5.2-b
---

Found 2026-11-30 by the Sprint 756 conductor on the Windows test host (A1). Root cause: contract/run.go buildProcessEnv keys env vars case-sensitively; on Windows the variable is named Path, so vals["PATH"] is missing and --path sets a second PATH holding only the prefix; the child sees a PATH without the candidate ("bashy: not found" in every assertion). Same pattern in cert/mutate.go:218/260 if they rebuild PATH. Fix: on Windows, match env keys case-insensitively (keep the original key's spelling, prepend with os.PathListSeparator); do not change other OSes. Regression test: a Windows-style base env with Path=... and --path X yields exactly one PATH-equivalent entry whose value is X;old (inject the goos, so the test runs on any OS). Verify: GOWORK=off go test ./contract/... ./cert/... . Commit in conform only, trailers Sprint: #756, Story: #<this story seq>, Story-ID: <this story id>, Agent: <binding>.
