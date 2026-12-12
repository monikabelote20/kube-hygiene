# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
aims to follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html) once it is released.

## [Unreleased]

### Added

- `pdb-missing` rule (`warning`): Deployments and StatefulSets with two or more replicas that no
  PodDisruptionBudget in their namespace selects. Budgets are read from every input file and matched
  with full label selector semantics (`matchLabels`, `In`, `NotIn`, `Exists`, `DoesNotExist`).
- Pod template labels are now kept for every workload kind.
- `-f` accepts directories (searched recursively for `*.json`, in lexical order) and can be
  repeated; every finding records its source file.
- `single-replica` rule (`info`): Deployments, StatefulSets and ReplicaSets with one replica, or
  with `replicas` omitted.
- Severity levels (`info`, `warning`, `error`) on every rule.
- `-min-severity` to hide findings below a level.
- `-fail-on` to exit with status 1 when a finding reaches a level; exit status 2 for bad flags or
  unreadable input.
- `kube-hygiene.io/ignore` annotation to suppress specific rules (or `*`) per workload, with
  suppressed findings counted in the summary.
- `run-as-root` rule: containers without `runAsNonRoot: true` or a non-zero `runAsUser`, following
  pod-to-container inheritance.
- `privileged` rule: privileged containers and `allowPrivilegeEscalation` not set to `false`.
- `host-access` rule: `hostPath` volumes and `hostNetwork`.
- JSON output with per-rule and per-severity summaries.
- SARIF 2.1.0 output with stable fingerprints for GitHub code scanning.
- `probes` rule: missing readiness or liveness probes on long-running containers.
- CI with gofmt, `go vet`, `go test -race` and a build on Go 1.22 and 1.23.
- `resources` rule: missing CPU/memory requests or memory limit, including init containers.
- `image-tag` rule: untagged or `:latest` images, with digest-pinned images always passing.
- CLI reading `kubectl get -o json` output from stdin or a file.
- Detailed README, contributing guide and this changelog.

[Unreleased]: https://github.com/monikabelote20/kube-hygiene/commits/main
