---
name: write-tests
description: Write failing tests from an accepted spec, before the code exists
argument-hint: [spec file]
disable-model-invocation: true
---

Write the tests for the spec in $ARGUMENTS. Someone else writes the code, and can't change your tests.

1. Read the spec, `docs/ARCHITECTURE.md` and the existing tests of the packages involved. Stop if the spec's status isn't accepted.
2. If a criterion is unclear or can't be tested, stop and ask. Don't guess.
3. Write at least one test for each criterion, and put its number in the name, such as `TestStopAll_AC2`. Test what the spec promises, not how the code might do it. Use the routes and signatures in the spec, and the existing fakes.
4. Change only `_test.go` files and `testdata`. Don't write the feature, not even a stub.
5. Run `go vet` and the tests in `loopcast/`. The new tests must fail because the feature is missing, not because of a mistake in the test. Until the code exists, a new Go signature keeps its package from compiling; say so.
6. Report a table: criterion, test, how it fails now, and a wrong implementation that it would catch.
