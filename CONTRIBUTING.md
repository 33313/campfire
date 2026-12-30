# Contributing

Building, testing, the comment lint and the package map are in the [README](README.md#contributing).

## Sample team

Run `npm run dev` in the checkout to try local changes. Sign in as `maya` (admin) or
`priya`, `jonas`, `tomas` or `ellen` (members) with the password printed in the terminal.
The team, tickets, buckets and saved views come from [dev/data.js](dev/data.js).
Each run uses its own `.localhost` hostname so worktrees can run side by side without
sharing login cookies. If your browser cannot resolve it, use `127.0.0.1` with the same port.

## README previews

With Node 22.13 or newer, run `npm ci` if needed and `npx playwright install chromium` once.
The preview command builds the current checkout and starts its own copy of the sample team.

```sh
npm run previews
npm run previews -- cards/ticket
npm run previews -- screenshots/item
```

The first command writes all images. To write one, pass its path without `docs/` and `.png`.
Dates and snapshot names vary by run. Review the generated images before committing.
If a crop falls outside the viewport or its anchor changes size, check the page and adjust
the selector, expected size and crop in [capture.js](dev/previews/capture.js).

## Specification

[`SPEC.md`](SPEC.md) fixes behaviour: the entities, permissions, lifecycle, API, storage and agent
interface. [`DESIGN.md`](DESIGN.md) fixes the rules of appearance: colour and type tokens,
geometry, motion, icon paths. Neither describes the client screen by screen; the code does. Edit
them when a change breaks or adds a rule. Where they appear to disagree, `SPEC.md` wins.

## Tests

The browser suite runs in CI. Each checkout serves it on its own port (`E2E_PORT` overrides it), so
worktrees can run it side by side.

## Releases

Every merge into main that carries a change file is a release; nobody bumps a version or pushes a
tag by hand. A pull request adds one with `npm run changie -- new` (or, without prompts,
`npm run changie -- new --kind Fixed --body "…"`). changie is pinned in `package.json` and run
with `go run`, so there is nothing to install and nothing of it in `go.mod`.

From v1, a version promises compatibility for what other things depend on:

- **Databases and snapshots.** A binary opens any database or snapshot written by its own version or an
  earlier one, migrating it if it's older (README "Upgrading"). A schema change therefore needs a
  migration, not a major release.
- **The configuration file**: its keys and what they mean.
- **The command line**: commands, flags, and output a script reads (`campfire snapshot` prints the
  path of the snapshot).
- **The MCP tools**: names, arguments and result shapes.
- **Addresses kept outside the instance**: permalinks (`/SOL-42`), image addresses in item text
  (`/api/images/12`), a forge's webhook address, `/mcp`, and `/api/stream`, which proxies name.

The HTTP API is not covered, although scripts can use it with an access token. The client is served
by the same binary, and any release may change both together
([SPEC §11](SPEC.md#11-api-contract)), the live-update stream's payloads included.

The kind sets the bump. Breaking and Removed are incompatible changes to the covered surface:

| Kind | Bump |
|---|---|
| Breaking, Removed | major |
| Added, Changed, Deprecated | minor |
| Fixed, Security | patch |

A pull request that changes nothing for the people who run Campfire (tests, CI, contributor docs)
carries the `skip-changeset` label instead. The `changeset` check requires one or the other, and its
summary previews the release.

The `skip-ci` label skips the `ci` workflow's jobs on a pull request. Changing labels starts a new run,
so adding or removing `skip-ci` takes effect without a push. Tests on Windows run only on pushes
to main: in the `release` workflow if there is something to release, otherwise in `ci`. Nothing is tested
on macOS, because waiting for GitHub's macOS runners held up releases.

On the merge, [`release.yaml`](.github/workflows/release.yaml) runs the Go tests on Linux and Windows.
Only if both pass does it write `CHANGELOG.md`, build the binaries, [sign](#release-signing)
`SHA256SUMS`, commit and tag `Release vX.Y.Z` with the deploy key in the `GH_DK` secret, push the image to
ghcr.io, and publish the GitHub release. If a runner was unavailable or a later step failed, rerun it: it also
finishes a release that was tagged but not published. If main moves while the tests run, the run for
the newer push releases both changes together.

Third-party actions are pinned to a commit, with the release in the step's name. To update one, change
both. `gh api repos/docker/login-action/commits/v4.8.0 --jq .sha` prints a release's commit. GitHub's own
`actions/*` stay on their version tags.

### Release signing

An Ed25519 key signs each release's `SHA256SUMS`. The private key is the `RELEASE_SIGNING_KEY` repository
secret, which only the signing step gets. The public key is
[`internal/updates/release-key.pem`](internal/updates/release-key.pem), built into every binary. If either
is missing or they don't match, the release stops before it is tagged.

To make a key, run this in the repository:

```
(umask 077; openssl genpkey -algorithm ed25519 -out ~/campfire-release-key.pem)
openssl pkey -in ~/campfire-release-key.pem -pubout -out internal/updates/release-key.pem
gh secret set RELEASE_SIGNING_KEY < ~/campfire-release-key.pem
```

Commit `internal/updates/release-key.pem`. Move the private key to a password manager and delete the file:
GitHub never shows a secret again.

**An installed binary trusts only the key it was built with.** After a change of key, every existing
installation refuses new releases, and its owner has to [check](README.md#check-a-release) and install one
by hand, once. So change the key only if it is lost or leaked:

- **Lost**, meaning both the secret and the backup are gone: make a new key and release. If only the
  secret is gone, set it again from the backup.
- **Leaked:** do the same right away, and replace the secret first. Until people install the new release,
  their binaries still trust the leaked key. Someone who has it and can also publish on the releases page
  could send them an update. Delete any release you didn't make.

In both cases, say in the change file that this release has to be installed by hand, and why.
