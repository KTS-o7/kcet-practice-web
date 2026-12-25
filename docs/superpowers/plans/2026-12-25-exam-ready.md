# Exam readiness implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship faster practice with configurable, selectable exams and a repeatable contributor workflow.

**Architecture:** Go validates the embedded corpus and owns attempt rules, deadlines, marking and summaries. React derives the current exam from the route or attempt, preloads likely work, and keeps query data scoped to the signed-in user and exam.

**Tech Stack:** Go 1.27, SQLite, React 19, TypeScript, TanStack Query, Vite, Bun and Brave.

**Spec:** docs/superpowers/specs/2026-12-25-exam-ready-design.md

## Global Constraints

- Production ships only KCET and keeps its data, URLs and default +1/0 grading. 2–26 options, single or multiple selection, zero for skipped. No new dependency or CI workflow. Keep authentication, CSP, consent and student data private. Default to the shared full-test timer with an option for section clocks. Keep 10 s final-save grace.
- Use signed Git commits after checking git config user.email matches shentharkrishnatejaswi@gmail.com. Never add attribution trailers, bypass the UI hook or push a worktree. One verified PR from the integration branch.
- Local test traffic uses disposable accounts and scratch databases. No live sign-ups or analytics events from automation.

## Review Focus

- Reopening an attempt from another exam should use its own metadata and links even with a different device preference.
- A sparse bank, different section sizes and reused chapter IDs must not mix data or inflate available counts.
- A retry after submission must return the recorded result. A late save or reveal must not change it.
- Switching users, a stale exam URL, blocked storage or analytics opt-out must not expose another account or exam's state.
- A large review, a delayed download or reduced motion must leave the page readable and responsive.

---

### Task 1: Exam contract, scoring and durable attempts

**Files:** Go backend files except main.go, new Go tests and optional extra Go files. No frontend edits.

**Interfaces:**
- Profile adds optional `scoring: {correct: number, wrong: number, partial?: number}` in marks (positive correct, non-positive wrong, up to two decimals, defaults 1/0). Optional section `paper: {questions: number, duration_s: number}` overrides the shared paper object. Both fields may be absent on old data. Expose normalized scoring in meta.
- Profile `timing` is shared or section. For separately timed full attempts return `section_windows: {subject,starts_at,ends_at}[]` with Unix seconds. Enforce windows on write and in the UI. Cover resume, advancing, deadlines and late saves.
- `selection` (single or multiple) and `scoring` inherit from profile through section and optional subsection to question. Ordered section.subsections carry id, name, questions and optional answer_limit. The learner can select any K questions when limited. Enforce limits and return 422 for invalid saves. Resolve per-question policy and show it in the runner. Responses use choices arrays, retaining legacy choice compatibility. Review includes marks. Test exact sets, partial subsets and over-limit or wrong choices.
- Attempt keeps `total` as question count. API `score` is marks or null. Add `max_score` and `scoring` plus `paper` (year id), `chapters` (chapter selection), `include_oos` for retakes as applicable. Persist the settings at creation. Existing attempts remain +1/0. Preserve integer correct counts internally for rollback. Admin student aggregate score/total are earned/possible marks. Raw correct/answered counts still represent accuracy. Skips include questions never visited. Full tests count in each section's progress.
- POST create and submit accept `?detail=1` to return the same AttemptDetail as GET (including server time and review with no answers before reveal/submit), avoiding a second request. Legacy response shapes without the flag. Reveal returns the locked `choice` in addition to the existing review fields. Preserve exam catalog schema.

- [ ] **Step 1: Write failing Go tests** with two synthetic exams, overlapping section/chapter IDs, unequal sections, +4/−1 and fractional penalties, wrong, alternate accepted, skipped, reveal lock, duplicate submit, expiry, invalid paper/section and all five modes. Run focused tests and note failures.
- [ ] **Step 2: Implement validation** for new fields and existing profiles, URL-safe IDs, verified answers, required content, image references and malformed profiles without breaking KCET. Include a loader test using the embedded production bank so errors fail go test. Allow empty sections. Skip non-verified records when validating answer content. No network lookups.
- [ ] **Step 3: Implement settings and scoring** using additive migration v8 (base v7, no open PRs). Store marks exactly, keep old scores stable across profile changes and guard against save/submit races. Keep the 10-second server grace. Match section timing, full duration sum, and year scaling (floor and minimum 1 second). No duplicate IDs in a draw. Count skipped correctly across chapters and exams, and finalize expired attempts before reading stats. Test on a pre-v8 database.
- [ ] **Step 4: Optimize the API** using optional detailed responses. Avoid redundant selection work and repeated bank scans on metadata requests. Confirm admin and student data isolation and review authorization.
- [ ] **Step 5: Run go test ./... and go vet ./...**, inspect changes and commit only Go files. Integration handles clean build, backup, deployment and CLI.

---

### Task 2: Selection, navigation and startup

**Files:** main.go, web/index.html, web/src/main.tsx, router.tsx, components/Shell.tsx, lib/{queries,api,exam,analytics,types}.ts, lib/ExamProvider.tsx, routes/{Login,Home,History,Progress,Setup,Admin,AdminStudent}.tsx, shared UI and tests.

**Interfaces:** Use Task 1's contract. Expose exam.href(path) to scope URLs for multi-exam sessions. Test/results use the attempt ID. Keep existing unscoped URLs for single exam.

- [ ] **Step 1:** Reproduce the waterfall with Brave. Test account-specific preference, URL precedence, invalid choices, unknown exams and a single exam.
- [ ] **Step 2:** Deliver the public exam summaries with the shell and a cookie-presence hint only. Keep authenticated data out of HTML. Parallelize account, metadata and page requests, preload fonts, warm route chunks on intent and avoid duplicate login reads. Keep dev-server fallback.
- [ ] **Step 3:** Add chooser and switcher, handle deep links, navigation and page titles, reset filters on exam changes. Support admin switching on student detail. Use profile paper settings, accurate counts, marks, percentages and retakes. Track exam changes only when allowed. Test browser history, scoped routes, logout and mobile wrapping.
- [ ] **Step 4:** Test on two exams with overlapping keys and blocked storage. Run typecheck, lint, build and commit.

---

### Task 3: Runner and results responsiveness

**Files:** web/src/routes/{Test,Results}.tsx, components/test, lib/{autosave,markdown,format}.ts, index.css and tests.

**Interfaces:** Consume Task 1 attempt detail and Task 2's scoped links. Use React Query to pass authoritative attempt state straight from create/submit to runner/review.

- [ ] **Step 1:** Reproduce excessive results work with the 180-question baseline. Check for lost responses on fast navigation or delayed requests.
- [ ] **Step 2:** Isolate score animation, bound math rendering and memory, avoid offscreen work, keep review filters accessible. Avoid flashing while moving between questions. Keep timer and autosave independent of UI rerenders and handle retries, duplicate and pending actions.
- [ ] **Step 3:** Test reveal, save, leave, resume, expiry, score and retake. Compare reduced motion, interaction timing and layout. Commit.

---

### Task 4: Contributor workflow and release

**Files:** main.go, dev/sample-corpus, docs/api.md, docs/deploy.md, docs/analytics.md, docs/design.md, contributor instructions and local checks.

- [ ] **Step 1:** Add `-check-corpus` validation without a database or server. Supply a synthetic two-section exam outside production and instructions for adding exams. Validate production and sample, including a deliberately broken fixture.
- [ ] **Step 2:** Run browser/API scenarios, compare baseline and candidate, inspect screenshots, test migration and rollback using a private database copy. Review all diffs. Run Go vet/test/build, frontend checks, React Plumber, clean Linux build and check corpus diff. Commit and verify on the integrated tree.
- [ ] **Step 3:** Push verified branch, open PR, check review and CI, squash-merge with clean body, verify tree equality, deploy and verify production health, data counts and score digest.
