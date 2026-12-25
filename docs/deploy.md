# Deploying

`scripts/deploy.sh` ships **exactly the commit on GitHub's `main`**. Nothing else in your project folder goes live.

```sh
git checkout main && git pull --ff-only
scripts/deploy.sh
```

It refuses to run unless:

- the folder is on `main`,
- no tracked file has uncommitted changes, and
- your `main` is the same commit as GitHub's `main`. If not, pull or push first.

Then it:

1. Exports that commit with `git archive` into a temporary folder and builds there. It exports only the Go files, `web/` and `corpus/`, which is everything the binary embeds. Uncommitted edits, other sessions' branches, `work/`, and gitignored files can't get in.
2. Installs frontend packages from the committed `web/bun.lock` (`--frozen-lockfile`), so every build uses the same versions.
3. Stamps the commit into the binary. `https://<site>/healthz` reports it as `"version"`, so you can always see what's live.
4. Copies the binary to the server, keeps the previous one as `kcet.prev`, and restarts the service.
5. Waits until `/healthz` reports the **new** version. If it doesn't within 15 seconds, it rolls back to `kcet.prev`.

Only the binary (`$DIR/kcet`) is replaced. The database (`$DIR/data/kcet.db`) is never touched, and schema migrations are additive.

To check that a commit builds without shipping anything, run `scripts/deploy.sh --build-only`. It builds the current commit the same clean way and works on any branch.

## Check the corpus before you deploy

The corpus is embedded in the binary, so a broken exam folder is a broken build. Check it first:

```sh
go build -o /tmp/kcet . && /tmp/kcet -check-corpus
```

It prints one line per exam (`kcet: 3 sections, 7870 questions (13 flagged), 57 papers`) and exits 0. If an exam folder is wrong it exits 1 and the loader's reason is on stderr. To check a folder of exam folders on disk, add `-corpus path/to/folder` — that is how you check an exam before it is merged. No database and no server are involved. See [adding-an-exam.md](adding-an-exam.md).

## The question bank

Deploys ship `corpus/` as committed. **`scripts/assemble.py` is not part of deploying.**

To fix a question, edit its JSON under `corpus/kcet/questions/` (stem, options, answer or status), open a PR, merge it, then deploy.

Run `scripts/assemble.py` only after extracting new papers into `work/`:

```sh
python3 -I scripts/assemble.py
git diff --stat corpus/     # review before committing
```

`assemble.py` rebuilds the past-paper, Exemplar and NEET files from scratch, using `work/<job>/`. That folder exists only on the machine that did the extraction, and it's gitignored. So re-running assemble **undoes hand edits** to those files. Check `git diff corpus/` and re-apply any fixes it reverts before committing.

The practice-bank files (`corpus/kcet/questions/*/bank-kcet.json`) are different. Assemble only re-applies the "a blind solver must agree with the key" rule to them, so hand edits there survive.

## Adding an exam

The data contract and the steps are in [adding-an-exam.md](adding-an-exam.md). `dev/sample-corpus/` holds a small
working example: a sample KCET and a synthetic `demo-exam` that shows what a second exam needs. Start a local build with
`-dev -corpus dev/sample-corpus -db /tmp/kaagada-sample.db` to try it.

