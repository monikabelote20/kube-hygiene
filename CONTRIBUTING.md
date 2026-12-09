# Contributing to kube-hygiene

Thanks for helping make Kubernetes workloads a little safer. This guide explains how to build and
test the project, the standards a change has to meet, and how to add a rule.

## Principles

- **Standard library only.** `kube-hygiene` has no third-party dependencies, and pull requests that
  add one will usually be declined. If you need YAML, colour output or a CLI framework, there is
  almost always a small standard-library way to do it.
- **Low noise.** A rule should flag something a reviewer would actually ask to change. If a rule
  needs many exceptions in normal clusters, it belongs at `info` severity or not at all.
- **Clear messages.** Every finding says what is wrong and, where it fits, what to set. Messages
  are lower case, without a trailing full stop, and short enough for the text table.
- **Stable output.** Sorting, rule IDs and SARIF fingerprints are part of the interface. Changing
  them breaks people's baselines and code scanning history, so call it out in the pull request.

## Getting started

You need Go 1.22 or newer and `make`.

```bash
git clone https://github.com/monikabelote20/kube-hygiene.git
cd kube-hygiene
make test lint
make build && ./bin/kube-hygiene -version
```

Try it against a cluster you have read access to:

```bash
kubectl get deploy,sts,ds,cronjob -A -o json | ./bin/kube-hygiene
```

## Writing a rule

1. **Choose an ID.** Lowercase and hyphenated, named after what it checks: `image-tag`,
   `single-replica`, `pdb-missing`.
2. **Choose a severity.**
   - `error`: a security boundary is broken (privileged, host access).
   - `warning`: a reliability or hardening gap most teams should fix.
   - `info`: often fine on purpose, but worth knowing about.
3. **Implement the `Rule` interface** in `internal/rules/<name>.go`:

   ```go
   // PDBMissing flags multi-replica Deployments that have no PodDisruptionBudget.
   type PDBMissing struct{}

   func (PDBMissing) ID() string          { return "pdb-missing" }
   func (PDBMissing) Description() string { return "Multi-replica workloads have a PodDisruptionBudget" }
   func (PDBMissing) Severity() Severity  { return Warning }

   func (r PDBMissing) Check(w manifest.Workload) []Finding {
       // return one Finding per problem; leave Severity unset, Evaluate fills it in
   }
   ```

   - Use `allContainers(w)` if the rule should look at init containers as well.
   - Set `Container` on the finding when the problem is in one container, so the text output and
     the SARIF fingerprint identify it.
   - Follow Kubernetes defaulting and inheritance rules (for example, container `securityContext`
     overrides the pod's). Get these right and document them in a comment.
4. **Register it** in `Default()` in `internal/rules/rules.go`.
5. **Test it** with a table-driven test in `internal/rules/<name>_test.go`. Cover:
   - a workload that passes;
   - each way it can fail;
   - omitted fields and defaults;
   - each supported kind the rule treats differently (for example, Jobs vs Deployments).
6. **Document it** in the rules table and rule details in `README.md`, and add a line under
   `Unreleased` in `CHANGELOG.md`.

## Code style

- `gofmt` formatting and `go vet` clean (`make lint`).
- Tests run with the race detector (`make test`).
- Exported identifiers have doc comments; unexported helpers get one when the logic isn't obvious.
- Keep `cmd/kube-hygiene/main.go` thin: flag parsing, wiring and exit codes. Logic lives under
  `internal/`.

## Commit messages

- Imperative mood, capitalised, no trailing full stop: `Add PodDisruptionBudget rule`.
- Subject under about 72 characters. Use the body to explain why, and to mention behaviour changes
  such as a new default.
- Reference issues in the body: `Closes #7`.

## Pull request checklist

- [ ] `make lint test` passes
- [ ] new rules or flags have tests
- [ ] README and CHANGELOG are updated
- [ ] output changes (IDs, messages, sorting, SARIF) are called out in the description

## Reporting issues

Please include the `kube-hygiene -version` output, the command you ran, and a minimal JSON
manifest that reproduces the problem. Strip names, namespaces and images you don't want to share.

## License

By contributing you agree that your contributions are licensed under the [MIT License](LICENSE).
