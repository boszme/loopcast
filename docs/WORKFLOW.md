# How changes are made

AI agents write most of the code here. Whoever writes the code must not be able to change what judges it. Prompts don't enforce that, so GitHub does.

## How much process

| Change | Steps |
| --- | --- |
| Docs, or a dependency update | Pull request |
| Bug fix | A failing test first, then steps 3 to 6 |
| Small feature | All steps; you write the spec |
| Large or uncertain feature | All steps; an architect drafts the spec, and an ADR in `docs/adr/` |

## Steps

1. **Spec.** Copy `docs/specs/TEMPLATE.md` to `docs/specs/NNNN-name.md`. Ask an agent which cases are missing. Set the status to accepted.
2. **Tests.** On a new branch, a test writer turns every criterion into at least one test, named like `TestStopAll_AC2`. In Claude Code: `/write-tests docs/specs/NNNN-name.md`. They must fail, because the code doesn't exist yet. Open a draft pull request.
3. **Approve the tests.** The owner reads them, then submits a review on the pull request: choose **Comment**, and start the text with `Tests approved`.
4. **Code.** A coder, which is a different model from the test writer, makes the tests pass. In opencode: the `coder` agent.
5. **Review.** A third model compares the change with the spec. In opencode: the `reviewer` agent. It only advises.
6. **Merge.** The owner reads the change and merges it when the checks are green.

If a test or the spec turns out to be wrong, the coder stops and says so. After a correction, repeat step 3.

## What enforces it

| Check | Stops |
| --- | --- |
| `approved-tests` | Adding, changing, skipping or deleting tests without approval, or after it |
| `go`, `container` | Code that fails the tests |
| Code owners (`.github/CODEOWNERS`) | Changing tests, specs, CI or these rules without the owner |
| Ruleset for `main` | Pushing to `main` directly, or merging past the checks |

The last two only separate anyone if agents use their own GitHub identity, and can't reach the owner's login or SSH key.

Not covered: tests that are too weak. Before approving them, ask whether each would fail if its criterion were broken.
