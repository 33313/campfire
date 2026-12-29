# Campfire

A Go server embeds a Svelte client and stores data in SQLite. Start with the
[package and task map](README.md#contributing). Read the relevant sections of
[SPEC](SPEC.md) for behaviour and [DESIGN](DESIGN.md) for appearance. Flag conflicts.
Edit those documents only when a rule changes.

## Working together

- Answer questions directly. For changes, report the result, checks and remaining risks.
  Keep routine plans and tool output brief. Ask when a decision affects scope or compatibility.
- Tickets live in Campfire MCP. For a ticket, read its description and relevant comments.
  Keep multi-session findings and the next step on the ticket when asked to track progress.
  Investigation, implementation and publishing have separate scopes.
- Keep UI copy, docs, change files and PRs plain and factual. Use descriptive names and
  tests. Comment lint allows directives and explicit exceptions (README).

## Local checks

- Never stop Campfire by process name. The maintainer runs ./campfire on port 8080.
  Use npm run dev for a disposable team. Stop only the server you started.
- Check whether node_modules is a symlink before changing dependencies. Claude worktrees
  can share it. Replace a shared link with a local install before running npm ci there.
- Run focused tests while editing, then go test ./... and npm test for code changes.
  The pre-commit hook also checks gofmt, npm run lint and go vet ./...
- Test behaviour. Reserve Playwright for browser flows, drag and drop, live updates,
  rendering and sanitising. Each test creates its own team with newTeam. For client
  changes run npx playwright test once locally (use -g for a focused run). For
  browser-specific CSS or JS also run once with --browser=firefox. Report unrelated failures.

## Shipping

- Use dev-120-slug and DEV-120: summary for ticket branches and commits. Keep signing
  enabled. If a key needs unlocking, ask the maintainer to run ssh-add.
- Follow [release compatibility and change files](CONTRIBUTING.md#releases).
  Ask before a breaking change. Follow the README migration steps for schema edits.
- Stack multi-part PRs with gh stack. Release binaries and Docker are the install paths.
  Tags stay on main.
