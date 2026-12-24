# UI drift check (pre-commit)

React Plumber is a dev-time checker for the React app in `web/`. It compiles the app's CSS and reports styling values that are not on the theme's tokens (`web/src/index.css`), plus a few craft, accessibility and security rules. It is pinned to an exact version in `web/package.json` and `web/bun.lock`.

## What runs

`.githooks/pre-commit` runs `plumber check` in `web/` whenever a commit stages anything under `web/`. It takes about a second and never edits source. A commit is blocked when the check finds drift that is not in the baseline ledger; everything already in the ledger passes.

The check makes no network calls in this mode. Its optional pieces are not installed: the in-page overlay, the GitHub Action and the agent hooks.

## Turning it on

The hook lives in `.githooks/`. After a fresh clone:

    git config core.hooksPath .githooks

It needs `bun install` in `web/` and Node 22.18 or newer.

## When it blocks a commit

Fix the finding, or record it as intended:

    cd web
    node node_modules/.bin/plumber ledger accept <key> --why "reason"
    git add .plumber/ledger.jsonl

`plumber check --new` lists only the new findings, and `plumber why <key>` explains one. The key is printed under each finding.

To commit without the check: `git commit --no-verify`, or `PLUMBER_SKIP=1 git commit`.

## The baseline

`web/.plumber/ledger.jsonl` records the 348 findings of 24 December 2026 as known debt, so only new drift fails. It was recorded with:

    node node_modules/.bin/plumber init --yes --family elevation=skip --family z=skip --family spacing=skip

Spacing, shadow and z-index tokens were skipped, so `web/src/index.css` is untouched and the check reports two setup gaps (no shadow or z-index tokens). They do not fail the check.

`web/.plumber/cache/` is the checker's cache. It is ignored and rebuilt on demand.

## Upgrading

The version is pinned exactly. To move to a newer release:

    cd web
    bun add -D --exact @unlocalhosted/react-plumber@<version>
    node node_modules/.bin/plumber check

Then commit `package.json`, `bun.lock` and any ledger changes the new version asks for.
