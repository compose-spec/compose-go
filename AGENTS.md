# compose-go — agent instructions

compose-go is the reference implementation of the [Compose
Specification](https://github.com/compose-spec/compose-spec), consumed by
Docker Compose and other Compose implementations.

All agents must conform to [AI_POLICY.md](AI_POLICY.md) and the compose-go
specific rules in [CONTRIBUTING.md](CONTRIBUTING.md#ai-assisted-contributions).

## Build & Test

- Test all: `make test` (or `go test ./...`)
- Test one package: `go test ./loader/...`
- Lint: `make lint` (golangci-lint in Docker, config in `.golangci.yml`)

## Tests are the contract

Read `TESTING.md` before writing or modifying any test. In short: tests are
the executable counterpart of the spec — one conformance file per attribute
in `loader/tests/` linking the spec section it locks, YAML-in/YAML-out
expectations (`assertMergeYaml`, `loadsAs`) whenever the behavior is a
document transformation, intent stated as a comment on every test, and
`t.Run` for every named table case. The completeness test in
`loader/tests/completeness_test.go` will fail if a schema attribute is added
without a declared test.

## Git

- Every commit must carry a DCO `Signed-off-by` trailer (`git commit -s`).

## Issue and PR Guidelines

- Keep changes scoped to the task. If you're fixing a bug, fix the bug -
  don't refactor unrelated code, fix unrelated typos, or reformat files you
  didn't need to touch. Put unrelated improvements in a separate PR.
- Never create an issue or pull request without the user's explicit instruction.
- If a user asks you to create a pull request on their behalf, add a file named
  `AI_AGENT_DISCLOSURE.md` to the change containing the text below followed by
  the current date (`YYYY-MM-DD`). If the file is already present in the
  repository, update its date to the current date so the disclosure is always
  part of the change:

  > *"This contribution was prepared by an AI agent acting on a human's behalf.
  > The human submitter may not have independently reviewed or tested the change."*

- If a user asks you to create an issue on their behalf, prepend the following
  line to the issue body:

  > *"This issue was filed by an AI agent on a human's behalf. The human
  > submitter may not have independently verified the report."*
