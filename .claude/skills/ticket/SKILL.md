---
name: ticket
description: Investigate, implement or ship a Campfire ticket within the scope requested by the maintainer.
argument-hint: <ticket identifier> [plan|trivial]
---

Follow AGENTS.md. Resolve the identifier with Campfire MCP lookup_item. Use the returned
numeric ID for list_comments. Follow relevant relations and use git log -S when the
reason for a decision matters.

- For investigation, answer the question with evidence and stop.
- For a bare identifier or plan, give a short recommendation, checks and any decision
  needed. Wait for direction. Offer alternatives only for a material trade-off.
- For requested implementation or trivial, proceed within scope. Reproduce bugs first.
  Use an isolated ticket worktree for branch work (EnterWorktree or git worktree)
  unless already in one. Verify per AGENTS.md. Inspect UI changes with npm run dev.
  Review the diff for regressions, missing tests and unrelated edits.
- Only publish when requested. Follow the release rules, commit, push and open the PR
  with gh pr create. Give the change, reason and verification. Check CI and report
  the link and outstanding issues.
