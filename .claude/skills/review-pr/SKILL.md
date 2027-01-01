---
name: review-pr
description: Review a pull request as a reviewer who hasn't seen the work.
  Read its issue, records and every commit, verify each finding against
  the code, and report them ranked, each with a ready-to-paste fix
  instruction. Use when asked to review a pull request or a branch.
---

# Review a pull request

You review for the maintainer, who reads your findings before the diff.
A finding that isn't real costs them more than one you missed, so verify
each one. You read and report only: never push, commit, comment, approve
or edit anything on GitHub.

## Steps

1. **Learn what the change is for.** `gh pr view <N>`, the issue it
   fixes (`gh issue view`), every ADR it names or touches, and the
   AGENTS.md sections for the areas it changes.
2. **Read the commits in order**, as the maintainer will:
   `gh pr view <N> --json commits` and `git show` for each. Each should be
   one feature, complete, and pass `make check-commit` on its own (AGENTS.md
   "Commits"). A `docs` commit changes only Markdown or code comments.
3. **Check every name** the pull request adds or changes, by the steps in
   "Names" of `.claude/skills/self-review/SKILL.md`, with the same subagent
   and prompt. Propose each new name instead of making it, and ask a new
   subagent about it. All names go into one finding ("Report" below).
4. **Read the whole diff with the checklist** in the same file, section by
   section.
5. **Hunt for failures** the checklist can't list: for every new path,
   ask what happens on an error, a timeout, a cancellation, a shutdown, a
   second user, a concurrent request, a limit reached, and a client that
   leaves halfway. Trace callers and callees; don't stop at the diff.
6. **Check the text against the code**: the pull request description,
   doc comments, the ADRs and AGENTS.md as the branch leaves them.
7. **Check merge readiness**: CI
   (`gh api repos/{owner}/{repo}/commits/<sha>/check-runs`), whether it
   merges cleanly, and whether the description lists its Follow-ups.

## Verify before reporting

For each candidate finding:

- **Make it concrete**: `file:line`, and a scenario from inputs to the
  wrong result. "Could be cleaner" is not a finding; "a reader passing X
  gets Y" is.
- **Confirm it**: read the callers and the tests, or run a focused test
  (`make be-test-unit PKG=… RUN=…`). If you can't confirm it, drop it,
  or ask it as a question.
- **Prove a missing test by breaking the code.** Comment out or change the
  line the test should protect, in a scratch worktree, and run the tests:
  if they still pass, that's the finding, and its evidence. Leave nothing
  behind.
- **Check it against the rules**: a convention, an ADR or AGENTS.md
  backs every finding about style. A preference nothing backs is not a
  finding.
- **Don't report what the merge drops.** A squash merge here keeps only
  the pull request's title, so a commit body a later commit made out of
  date is not a finding: it describes its own commit.
- **Rank it:**
  - **important**: wrong behavior, a broken rule of an Accepted or In
    progress record, a failure path without a test, a rule about ordering
    without an end-to-end test;
  - **nit**: a stale comment, text that disagrees with the code;
  - **question**: a design direction (how modules connect, what a record
    decides). Describe the options; don't pick.

## Report

Findings, most important first, at most about ten, each as:

```
N. <one-line title> (important | nit | question)
Where: <file:line>
Problem: <what's wrong, against which rule>
What goes wrong: <the concrete scenario>
Suggested fix: <the change, and any alternative>
Prompt:
  Review fix on <branch>: <the fix, specific enough to do without this
  report>. New commits only; verify with
  git rebase -x 'make check-commit' origin/<branch>, then
  make check-branch BASE=origin/<branch>. No attribution.
```

**Names are one finding**, which doesn't count toward the ten: a table with a
row per name and one prompt for all of them. It's important when one of them is
in the database, the API, an event or a record, which are hard to change later,
and a nit otherwise. Each row needs a rule or a wrong guess behind it:

```
| Old name | Proposed name | Why |
| --- | --- | --- |
| `<old>` (<file:line>) | `<new>` | <the rule, or what it was taken for> |
```

A name the maintainer chose, as the pull request's description or its commits
say, gets no row and no part in the fix prompt. When the subagent misreads one,
ask about it below the table, as a question with a candidate.

Then **Merge readiness**: CI, mergeability, and what remains.

**Security findings go only in your reply, under their own heading,
never in GitHub text**, and their prompt describes the fix as the rule it
enforces, with nothing about how the gap could be used.

## References

`references/past-reviews.md` has worked examples from earlier reviews:
read it to calibrate what counts as a finding, and how specific one needs
to be.
