# kube-hygiene

[![ci](https://github.com/monikabelote20/kube-hygiene/actions/workflows/ci.yml/badge.svg)](https://github.com/monikabelote20/kube-hygiene/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/go-1.22%20%7C%201.23-00ADD8?logo=go&logoColor=white)
![Dependencies](https://img.shields.io/badge/dependencies-none-brightgreen)
![SARIF](https://img.shields.io/badge/output-text%20%7C%20json%20%7C%20sarif-informational)
![License](https://img.shields.io/badge/license-MIT-blue)

**A fast, zero-dependency linter for Kubernetes workloads that catches reliability and security
gaps before they reach production.**

`kube-hygiene` reads the JSON that `kubectl get -o json` prints, checks every container in every
workload against a set of focused rules, and reports what is missing: resource requests, probes,
pinned images, a non-root user, safe privilege settings, and enough replicas to survive a node
drain. It needs no cluster credentials of its own, runs in milliseconds, and fits into CI with
exit codes and SARIF output for GitHub code scanning.

```text
$ kubectl get deploy,sts,ds,cronjob,pdb -A -o json | kube-hygiene
warning  image-tag       CronJob/ops/backup               [backup]  image bitnami/kubectl:latest uses the :latest tag
error    privileged      CronJob/ops/backup               [backup]  allowPrivilegeEscalation is not false
warning  resources       CronJob/ops/backup               [backup]  missing requests.memory, limits.memory
warning  run-as-root     CronJob/ops/backup               [backup]  may run as root: set runAsNonRoot: true or a non-zero runAsUser
error    host-access     DaemonSet/monitoring/node-agent            volume "proc" mounts host path /proc
warning  resources       Deployment/shop/api              [api]     missing requests.cpu, limits.memory
info     single-replica  Deployment/shop/api                        runs a single replica; a node drain or rollout makes it unavailable
warning  probes          Deployment/shop/worker           [worker]  missing livenessProbe
info     single-replica  Deployment/shop/worker                     runs a single replica; a node drain or rollout makes it unavailable

14 workloads checked, 9 findings (2 error, 5 warning, 2 info)
```

---

## Contents

- [Why](#why)
- [Features](#features)
- [How it works](#how-it-works)
- [Rules](#rules)
- [Installation](#installation)
- [Usage](#usage)
- [Input](#input)
- [Output formats](#output-formats)
- [Using it in CI](#using-it-in-ci)
- [Suppressing findings](#suppressing-findings)
- [Project layout](#project-layout)
- [Development](#development)
- [Design decisions](#design-decisions)
- [Roadmap](#roadmap)
- [Contributing](#contributing)
- [License](#license)

## Why

Most Kubernetes outages and audit findings come from a handful of settings that are easy to
forget: a container with no memory limit that gets OOM-killed under load, a Deployment with one
replica that goes down during a node upgrade, an image tagged `:latest` that changed under you,
a container that runs as root because nobody set `runAsNonRoot`. Admission controllers can block
these, but many teams need something lighter first: a report on what is already running, and a
check in CI that stops new problems without blocking the whole pipeline on old ones.

`kube-hygiene` is that lighter step. It is a single static binary with no dependencies outside the
Go standard library, so it is easy to audit, easy to vendor and easy to run anywhere `kubectl`
runs.

## Features

- **Eight rules** for the gaps that cause the most incidents: resources, image tags, probes,
  root users, privileged containers, host access, single replicas and multi-replica workloads
  with no PodDisruptionBudget.
- **PodDisruptionBudget matching** across all inputs, with full label selector support
  (`matchLabels` and every `matchExpressions` operator), scoped by namespace.
- **Three severities** (`info`, `warning`, `error`) with `-min-severity` to hide noise and
  `-fail-on` to choose what blocks a pipeline.
- **Works on live clusters and on files**: pipe `kubectl get -o json` in, or point `-f` at JSON
  files and directories rendered from Helm or Kustomize.
- **Every container is checked**, including init containers, with the container named in the
  finding.
- **SARIF 2.1.0 output** with stable fingerprints, so GitHub code scanning tracks each alert across
  runs instead of reopening it.
- **JSON output** with per-rule and per-severity counts for dashboards and scripts.
- **Per-workload suppressions** through an annotation, with suppressed findings still counted.
- **Zero dependencies**: standard library only, `go vet` and `go test -race` clean.

## How it works

```mermaid
flowchart LR
    A["kubectl get ... -o json<br/>(stdin)"] --> D
    B["-f file.json<br/>-f dir/"] --> D
    D["Decode<br/>List, single object or<br/>concatenated documents"] --> W["Extract pod templates<br/>Pod, Deployment, StatefulSet,<br/>DaemonSet, ReplicaSet, Job, CronJob"]
    D --> PDB["Collect PodDisruptionBudgets<br/>from every input"]
    W --> MATCH["Match budgets to pod labels<br/>per namespace"]
    PDB --> MATCH
    MATCH --> R["Run rules<br/>per workload and container"]
    R --> S{"Ignore annotation?"}
    S -->|"yes"| X["Counted as suppressed"]
    S -->|"no"| F["Filter by -min-severity"]
    F --> O["Render<br/>text / json / sarif"]
    O --> E{"-fail-on reached?"}
    E -->|"yes"| E1["exit 1"]
    E -->|"no"| E0["exit 0"]
```

1. **Decode.** Input can be a `List` (what `kubectl get` prints for several objects), a single
   object, or several JSON documents one after another. Every object keeps the file it came from.
2. **Extract.** For each supported kind, the pod template is pulled out (for a CronJob, from
   `spec.jobTemplate.spec.template`), along with its pod labels and the replica count where it
   applies. PodDisruptionBudgets from every input file are matched against those labels within the
   same namespace. Other kinds, such as Services and ConfigMaps, are skipped.
3. **Evaluate.** Each rule looks at the workload and each of its containers and returns findings
   with a rule ID, severity, workload reference (`Kind/namespace/name`), container and message.
4. **Suppress and filter.** Rules listed in the workload's `kube-hygiene.io/ignore` annotation are
   dropped and counted; findings below `-min-severity` are hidden.
5. **Report and exit.** Findings are sorted by workload and rendered; the exit code reflects
   `-fail-on`.

## Rules

| Rule | Severity | What it checks | Why it matters |
|------|----------|----------------|----------------|
| `resources` | warning | Every container, including init containers, sets CPU and memory **requests** and a **memory limit** | Without requests the scheduler packs pods blindly; without a memory limit one leak can starve the node |
| `image-tag` | warning | Images are not untagged or `:latest`; digest-pinned images (`@sha256:...`) always pass | Mutable tags make rollbacks unreliable and deployments unreproducible |
| `probes` | warning | Long-running containers define both `readinessProbe` and `livenessProbe` | Without readiness, traffic hits pods that aren't ready; without liveness, hung processes are never restarted |
| `run-as-root` | warning | Containers set `runAsNonRoot: true` or a non-zero `runAsUser`, at container or pod level; `runAsUser: 0` is reported explicitly | A container escape from a root process is far more damaging |
| `privileged` | error | Containers are not `privileged` and set `allowPrivilegeEscalation: false` (it defaults to `true` when unset) | Privileged containers have full access to the host |
| `host-access` | error | Pods don't mount `hostPath` volumes or use `hostNetwork` | Host mounts and host networking break the isolation between pod and node |
| `single-replica` | info | Deployments, StatefulSets and ReplicaSets run more than one replica (an omitted `replicas` counts as 1) | One replica means downtime on every node drain, eviction or rollout |
| `pdb-missing` | warning | Deployments and StatefulSets with two or more replicas are selected by a PodDisruptionBudget in their namespace | Without a budget, a node drain during an upgrade can evict every replica at once |

### Rule details

**`resources`** deliberately does not require CPU limits. CPU limits cause throttling even when the
node has idle CPU, and many teams leave them off on purpose. Memory limits are required because
memory is not compressible: exceeding it means an OOM kill either way, and a limit at least keeps
it to one container.

**`probes`** skips Jobs, CronJobs and init containers, which are expected to run to completion.

**`run-as-root`** follows Kubernetes' own inheritance: a container-level `securityContext`
overrides the pod-level one, so a pod-level `runAsNonRoot: true` covers every container that does
not override it.

**`single-replica`** is `info` because some workloads, such as singletons with leader election or
dev environments, run one replica on purpose. Use `-min-severity warning` to hide it, or the ignore
annotation for specific workloads.

**`pdb-missing`** matches each budget's selector against the workload's pod template labels, the
same way the eviction API does: every `matchLabels` pair and every `matchExpressions` requirement
(`In`, `NotIn`, `Exists`, `DoesNotExist`) must hold, an empty selector selects every pod in the
namespace, and a budget with no selector selects none. Budgets can come from any input file, so a
directory with deployments and budgets in separate files works. If the input contains no
PodDisruptionBudgets at all, the message says so: add `pdb` to the kinds you pass to
`kubectl get`, or the rule can't see the budgets you already have. Single-replica workloads are
left to `single-replica`, since no budget can keep one pod available through an eviction.

### Supported kinds

Pod, Deployment, StatefulSet, DaemonSet, ReplicaSet, Job and CronJob are linted.
PodDisruptionBudgets are read for `pdb-missing`. Anything else in the input is ignored, so you can
pipe in `kubectl get all,pdb -A -o json` without filtering first.

## Installation

With Go 1.22 or newer:

```bash
go install github.com/monikabelote20/kube-hygiene/cmd/kube-hygiene@latest
```

From source, with the version stamped from git:

```bash
git clone https://github.com/monikabelote20/kube-hygiene.git
cd kube-hygiene
make build            # writes bin/kube-hygiene
./bin/kube-hygiene -version
```

The result is a single self-contained binary with no runtime dependencies, so it can be copied
into any CI image.

## Usage

```text
kube-hygiene [-f FILE|DIR ...] [-format text|json|sarif]
             [-min-severity info|warning|error] [-fail-on none|info|warning|error]
             [-version]
```

| Flag | Default | Description |
|------|---------|-------------|
| `-f` | stdin | JSON file or directory to read. Repeatable. `-f -` reads stdin explicitly. |
| `-format` | `text` | `text`, `json` or `sarif` |
| `-min-severity` | `info` | Hide findings below this severity |
| `-fail-on` | `none` | Exit 1 if any reported finding is at or above this severity |
| `-version` | | Print the version and exit |

| Exit code | Meaning |
|-----------|---------|
| `0` | No findings at or above `-fail-on` |
| `1` | At least one finding at or above `-fail-on` |
| `2` | Bad flags or unreadable input |

### Examples

```bash
# everything running in the cluster, with budgets so pdb-missing can match them
kubectl get deploy,sts,ds,cronjob,job,pdb -A -o json | kube-hygiene

# one namespace, only warnings and errors
kubectl get deploy,sts -n shop -o json | kube-hygiene -min-severity warning

# a directory of rendered manifests plus one extra file
kube-hygiene -f manifests/ -f extra/job.json

# fail CI on security problems only, but still print everything
kube-hygiene -f rendered.json -fail-on error

# count findings per rule
kube-hygiene -f rendered.json -format json | jq '.summary.by_rule'
```

## Input

`-f` takes a file or a directory and can be repeated. Directories are walked recursively for
`*.json` files, read in lexical order, so the output is stable from run to run. With no `-f`, input
comes from stdin.

Each JSON source can contain:

- a `List`, as printed by `kubectl get <kinds> -o json`;
- a single object;
- several JSON documents one after another.

### Helm, Kustomize and YAML manifests

`kube-hygiene` reads JSON only, which keeps it dependency-free. Convert YAML with
[`yq`](https://github.com/mikefarah/yq), which prints one JSON document per YAML document:

```bash
helm template shop ./charts/shop -f values-prod.yaml | yq -o=json '.' > rendered.json
kube-hygiene -f rendered.json

kustomize build overlays/prod | yq -o=json '.' | kube-hygiene
```

Every finding records the file it came from (`source` in JSON, the artifact location in SARIF), so
results point at the right file even when you lint a whole directory.

## Output formats

### Text

The default. An aligned table with severity, rule, workload, container (in brackets) and message,
followed by a summary line that includes suppressed findings.

### JSON

Adds a summary by rule and by severity, for dashboards, trend tracking and scripts:

```json
{
  "source": "rendered.json",
  "workloads": 2,
  "summary": {
    "total": 3,
    "suppressed": 1,
    "by_rule": { "host-access": 1, "resources": 1, "single-replica": 1 },
    "by_severity": { "error": 1, "info": 1, "warning": 1 }
  },
  "findings": [
    {
      "rule": "host-access",
      "severity": "error",
      "workload": "DaemonSet/monitoring/node-agent",
      "message": "volume \"proc\" mounts host path /proc",
      "source": "rendered.json"
    },
    {
      "rule": "resources",
      "severity": "warning",
      "workload": "Deployment/shop/api",
      "container": "api",
      "message": "missing requests.cpu, limits.memory",
      "source": "rendered.json"
    }
  ]
}
```

### SARIF

SARIF 2.1.0 for GitHub code scanning and other tools that read it. Each result carries:

- the rule ID and a severity mapped to SARIF levels (`error`, `warning`, `note`);
- the source file as the artifact location;
- a stable `partialFingerprints` entry built from rule, workload and container, so an alert keeps
  its identity across runs and is closed when the problem is fixed.

## Using it in CI

### GitHub Actions with code scanning

```yaml
name: kube-hygiene
on:
  pull_request:
    paths: ["charts/**", "deploy/**"]

permissions:
  contents: read
  security-events: write

jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: "1.23"
      - run: go install github.com/monikabelote20/kube-hygiene/cmd/kube-hygiene@latest
      - name: Render manifests
        run: helm template shop ./charts/shop | yq -o=json '.' > rendered.json
      - name: Lint (SARIF for code scanning)
        run: kube-hygiene -f rendered.json -format sarif > kube-hygiene.sarif
      - uses: github/codeql-action/upload-sarif@v3
        with:
          sarif_file: kube-hygiene.sarif
      - name: Block on errors
        run: kube-hygiene -f rendered.json -fail-on error
```

### GitLab CI or any shell

```yaml
kube-hygiene:
  image: golang:1.23
  script:
    - go install github.com/monikabelote20/kube-hygiene/cmd/kube-hygiene@latest
    - kube-hygiene -f deploy/rendered/ -fail-on error
```

### Adopting it gradually

1. Start with `-fail-on none` and the JSON output to see where you stand.
2. Turn on `-fail-on error` (privileged containers and host access), which most clusters can meet
   quickly.
3. Fix or annotate the warnings, then move to `-fail-on warning`.

## Suppressing findings

A workload can opt out of specific rules with an annotation, for example a node agent that
genuinely needs host access:

```yaml
metadata:
  annotations:
    kube-hygiene.io/ignore: "host-access, run-as-root"   # or "*" for every rule
```

The annotation goes on the workload's own metadata (the Deployment, DaemonSet or CronJob), not on
the pod template. Suppressed findings are not shown, but they are counted in the summary line and
in the JSON `summary.suppressed` field, so an exception never becomes invisible. Keep a comment
next to each annotation explaining why.

## Project layout

```text
kube-hygiene/
├── cmd/kube-hygiene/
│   └── main.go          # flags, exit codes, wiring
├── internal/
│   ├── manifest/
│   │   ├── manifest.go  # decoding, pod template extraction, labels, replica counts
│   │   ├── budget.go    # PodDisruptionBudgets and label selector matching
│   │   └── load.go      # files, directories, repeated -f, stdin
│   ├── rules/
│   │   ├── rules.go     # Rule interface, Default(), Evaluate(), ignore annotation
│   │   ├── severity.go  # info / warning / error, parsing and JSON
│   │   ├── resources.go
│   │   ├── imagetag.go
│   │   ├── probes.go
│   │   ├── security.go  # run-as-root, privileged, host-access
│   │   ├── replicas.go  # single-replica
│   │   └── pdb.go       # pdb-missing
│   └── output/
│       └── output.go    # text, JSON and SARIF writers
├── Makefile
└── .github/workflows/ci.yml
```

Each rule has a matching `_test.go` file with table-driven tests.

## Development

```bash
make test    # go test -race ./...
make lint    # go vet + gofmt check
make fmt     # gofmt -w .
make build   # bin/kube-hygiene with the version from git describe
```

CI runs gofmt, `go vet`, `go test -race` with coverage and a build on Go 1.22 and 1.23 for every
push and pull request.

### Adding a rule

1. Create `internal/rules/<name>.go` with a type that implements the `Rule` interface: an ID, a
   severity, a short description and a `Check` method that returns findings for one workload.
2. Use `allContainers(w)` when the rule applies to init containers too.
3. Register it in `Default()` in `rules.go`.
4. Add table-driven tests in `internal/rules/<name>_test.go`: at least one passing and one
   failing case, and the edge cases (inheritance, defaults, omitted fields).
5. Add it to the rules table in this README and to `CHANGELOG.md`.

See [CONTRIBUTING.md](CONTRIBUTING.md) for the full checklist.

## Design decisions

- **JSON in, not YAML.** The Go standard library has a JSON decoder and no YAML decoder. Reading
  JSON keeps the binary dependency-free, and `kubectl` and `yq` already produce JSON.
- **Read what `kubectl` prints.** Linting the API server's view of a workload means defaults and
  mutations from admission webhooks are included, which is what actually runs.
- **No CPU limits rule.** See [Rule details](#rule-details); this is a deliberate choice, not an
  omission.
- **Severity is per rule, not configurable yet.** A small fixed set is easier to reason about in
  CI. A config file for overrides is on the roadmap.

## Roadmap

Planned work, roughly in order:

- [ ] Composite GitHub Action wrapper
- [ ] Rule: HA workloads without topology spread constraints or pod anti-affinity
- [ ] Rule: limit-to-request ratio above 4
- [ ] Rule: PodDisruptionBudgets that block every eviction (`maxUnavailable: 0`, or `minAvailable`
      equal to the replica count)
- [ ] Release workflow with cross-compiled binaries and checksums
- [ ] Config file for enabling, disabling and re-grading rules
- [ ] Baseline file, so CI fails only on findings that are not in the baseline
- [ ] Rule: `automountServiceAccountToken` not disabled where the workload doesn't need it
- [ ] Rule: `readOnlyRootFilesystem` and dropped capabilities (Pod Security Standards, restricted)
- [ ] Rule: CronJob `concurrencyPolicy`, history limits and `startingDeadlineSeconds`
- [ ] Markdown output for pull request comments
- [ ] Fuzz tests for manifest decoding

Changes are recorded in [CHANGELOG.md](CHANGELOG.md).

## Contributing

Issues and pull requests are welcome. Please read [CONTRIBUTING.md](CONTRIBUTING.md); in short:
keep it dependency-free, add table-driven tests for every rule, and run `make lint test` before
pushing.

## License

[MIT](LICENSE)

---

_Built by AI agent._
