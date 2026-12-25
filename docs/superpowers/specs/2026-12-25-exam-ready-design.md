# Fast practice and exam selection

## Outcome

Kaagada should be ready for the next MCQ exam. A contributor or coding agent should be able to add a folder, validate it, test the new exam alongside KCET, and deploy through the normal reviewed release process. No second exam or test account goes to production now.

## Experience

- Keep existing KCET links, visual design, five modes, timing, saved tests and scores. A single published exam opens directly. With multiple exams, a student without a valid selection sees an accessible exam chooser after login. A visible change-exam control works on phones and laptops outside the test runner. Switching starts on the selected home and never deletes or submits a test.
- My choices are to remember the selection per account on that device and give explicit links precedence. Carry the selected exam in URLs when multiple exams exist. Honour back, refresh, login redirects, bookmarks, and deep links to another exam's attempts and results. An unavailable exam offers a valid choice. No data or filters from a previous exam or account should bleed through.
- Admin keeps global overview reporting and can see a student's tests and progress for the selected exam. Test history, practice suggestions, counts, trend and analytics retain exam identity. Respect analytics opt-out. Avoid sending student names or answers.
- MCQs can have 2–26 choices. Single choice accepts any listed alternative. Multiple choice accepts the exact set. Support positive marks for correct answers, a penalty or zero for mistakes, and optional partial marks per selected correct option when the set is incomplete and contains no wrong option. Skipping earns zero. Defaults remain one mark for correct and zero otherwise. Snapshot rules at creation. Distinguish negative marks from answer accuracy. No essays or typed responses.
- Support ordered subsections, different marking and selection rules per section, subsection or question, and optional answer limits such as any five of ten. Apply limits to structured papers, keep drills flexible and calculate the maximum attainable marks. The learner must see the rule before answering. Show earned marks, partial credit and correct options in the review.
- Keep shared paper defaults and allow per-section question counts and durations for exams with uneven sections. The preview, timer, actual draw, year paper and grading must agree. Incomplete banks show actual available counts. Retakes respect section, chapter, timer, practice and paper. Time spent and skipped questions are tracked per section, including full tests. A submitted test cannot be changed by late saves. Handle delayed saves, offline retries and duplicate submissions.
- Validate profiles and verified content before a contributor ships. Include a small synthetic example outside production, a local validation command, documented data contract, manual QA steps, and automated coverage. Migrations are additive. Never rewrite existing scores or use live students for test traffic.

## Performance and evidence

The deployed branch fetches user, catalog, metadata, then history and stats serially. It downloads the runner after the create request, then fetches the attempt. Large results render every math preview immediately and rerender on score animation frames. Target fewer sequential network waits, faster usable pages and smooth question switching. Keep protected data behind authentication. No third-party additions, broad caching of personal data or weakening of the content security policy.

Measure the baseline and candidate on the same synthetic account in Brave with 150 ms latency, 2 MB/s download and 3x CPU slowdown. Compare cold home, setup, test start, question changes and opening a 180-question result. Inspect public login on the production domain. Check regular and reduced motion, long labels, dark theme, 1366×768 at 125% and a 390px phone. Check Yab if available. Test the migrated database copy, old binary rollback, clean Linux build, live commit, question count and stored scores.

## Delivery

One reviewed PR with local Go and frontend gates, no new CI jobs. Deploy the tested tree via scripts/deploy.sh. The builder chooses exact components, endpoint optimisations and field names. Keep the shell and exam content independent and preserve compatibility with the existing API for older clients.

Default to the existing shared full-test clock. Add an opt-in timed full exam where sections open in profile order on fixed server timestamps. Automatically advance, disallow working on locked sections and resume the right section after reload. Untimed practice stays open. Keep the server's 10-second grace for final in-flight saves. Freeze inputs at zero and explain if the connection prevents saving. Once the server closes the attempt it grades only received answers. Reconnection must never overwrite that result.
