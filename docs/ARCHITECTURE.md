# GapScope Architecture

> **Audience:** engineers who will build, review, deploy or extend GapScope.
> For a non-technical summary see [OVERVIEW_FOR_STAKEHOLDERS.md](OVERVIEW_FOR_STAKEHOLDERS.md).
> For quick start commands see the [README](../README.md).

**Document status:** describes the scaffold as committed plus the target design.
Every section marks what is **[Implemented]**, **[Written, unverified]**, or **[Planned]**.
If a statement is not marked, it is a definition or a rationale.

---

## Table of contents

1. [Purpose and scope](#1-purpose-and-scope)
2. [Problem statement](#2-problem-statement)
3. [Goals, non-goals and design principles](#3-goals-non-goals-and-design-principles)
4. [System context](#4-system-context)
5. [High-level architecture](#5-high-level-architecture)
6. [Component design](#6-component-design)
7. [Data model](#7-data-model)
8. [Analysis algorithm](#8-analysis-algorithm)
9. [Kubernetes deployment architecture](#9-kubernetes-deployment-architecture)
10. [Time, identity and attribution](#10-time-identity-and-attribution)
11. [Integration with inference-perf](#11-integration-with-inference-perf)
12. [Performance and overhead](#12-performance-and-overhead)
13. [Security model](#13-security-model)
14. [Failure modes and degradation](#14-failure-modes-and-degradation)
15. [Known limitations](#15-known-limitations)
16. [Testing strategy](#16-testing-strategy)
17. [Repository layout](#17-repository-layout)
18. [Roadmap with acceptance criteria](#18-roadmap-with-acceptance-criteria)
19. [Architecture decision records](#19-architecture-decision-records)
20. [Open questions](#20-open-questions)
21. [Glossary](#21-glossary)

---

## 1. Purpose and scope

GapScope explains **why GPU-backed inference gets slower under load** by looking at how the
host (CPU side) feeds the GPU. It observes CUDA runtime calls with eBPF, groups them by
benchmark stage, pod and GPU, and reports where the host stopped submitting work.

In scope:

- Host-side observation of CUDA kernel launches and blocking synchronizations.
- Attribution to Kubernetes pod, namespace and GPU.
- Alignment with load-test stage windows (primarily those of
  [inference-perf](https://github.com/kubernetes-sigs/inference-perf)).
- Offline analysis and reports; continuous low-overhead collection on GPU nodes.

Out of scope (for now): device-side profiling (SM occupancy, memory bandwidth), training
workloads, non-NVIDIA GPUs, request-level token metrics (inference-perf already owns those).

## 2. Problem statement

A load test reports symptoms: "at 20 QPS, time-to-first-token (TTFT) doubled." It does not
report causes. Engineers then guess across server logs, GPU dashboards and CPU metrics.

A frequent cause in LLM serving is that **the GPU waits for the CPU**: Python scheduler
overhead, CPU throttling from container limits, blocking synchronizations, slow host-to-device
copies, or lock contention. From outside, the GPU looks "underused" but nothing says why.

GapScope measures the **gaps in kernel submission** and the **blocking waits** per stage so
the question "is the host starving the GPU, and when?" has an evidence-based answer.

## 3. Goals, non-goals and design principles

### Goals

| ID | Goal |
|---|---|
| G1 | Zero application changes: no code, image or restart changes for the target workload. |
| G2 | Low, bounded overhead suitable for running during benchmarks and, later, continuously. |
| G3 | Results keyed by **stage, namespace, pod, GPU** so they join with benchmark reports. |
| G4 | Engine-agnostic: vLLM, SGLang, TGI or anything that drives CUDA. |
| G5 | Deterministic, testable analysis independent of Linux or GPUs. |

### Non-goals

| ID | Non-goal |
|---|---|
| N1 | Replace Nsight, CUPTI, DCGM or PyTorch Profiler. GapScope complements them. |
| N2 | Prove the device was idle. eBPF sees the host side only (see [section 15](#15-known-limitations)). |
| N3 | Parse HTTP, SSE or token streams in the kernel. |
| N4 | Generate load. inference-perf does that. |

### Design principles

1. **Separate collection from analysis.** Collection needs Linux, BTF and root. Analysis is
   pure Go over a documented file format, so it is portable and unit-testable on any laptop.
2. **Honest signals.** Name each metric for what it measures. A "launch gap" is a host
   submission gap, not "GPU idle time".
3. **Degrade, don't fail.** Unsupported kernel, driver or library produces a clear
   "not observed" result, not a crash or silent zeros.
4. **Bounded resources.** All BPF maps and buffers have fixed sizes; the agent has CPU and
   memory limits.

## 4. System context

```mermaid
flowchart LR
    subgraph Cluster[Kubernetes cluster]
        direction LR
        IP[inference-perf<br/>load generator]
        subgraph GPUNode[GPU node]
            MS[Model server pod<br/>vLLM / SGLang / TGI]
            GS[GapScope agent<br/>DaemonSet]
            CUDA[CUDA runtime / driver]
            MS --> CUDA
            GS -. observes via eBPF .-> CUDA
        end
        IP -- HTTP requests --> MS
    end
    IP -- stage windows<br/>reports --> AN[gapscope analyze]
    GS -- events --> AN
    AN --> OUT[Per-stage attribution<br/>JSON / HTML]
```

External actors and interfaces:

| Actor | Interface | Direction |
|---|---|---|
| Model server pod | CUDA calls, observed passively | in (observed) |
| inference-perf | Stage windows (start/end), reports | in |
| Kubernetes API / kubelet | Pod and device metadata | in |
| Prometheus / Grafana | Metrics endpoint | out **[Planned]** |
| Engineer | CLI `gapscope analyze`, reports | out |

## 5. High-level architecture

### 5.1 End-to-end overview

Single view of every component and how data flows between them. Colors show status:
green is implemented and tested, amber is written but unverified, grey dashed is planned.

```mermaid
flowchart TB
    subgraph LG["Load generation (existing)"]
        IP["inference-perf<br/>staged load"]
    end

    subgraph NODE["GPU node (Linux, BTF)"]
        direction TB
        subgraph WL["Workload pods"]
            MS["Model server<br/>vLLM / SGLang / TGI"]
        end
        subgraph CU["NVIDIA stack"]
            LIB["CUDA runtime / driver<br/>libcudart, libcuda"]
            GPU["GPU device"]
        end
        subgraph KERN["Kernel"]
            UP["uprobes / uretprobes"]
            BPFP["eBPF programs<br/>gapscope.bpf.c"]
            RB[("Ring buffer")]
        end
        subgraph AGENT["GapScope agent (DaemonSet)"]
            LOAD["Loader and attacher<br/>cilium/ebpf"]
            RD["Ring buffer reader"]
            ENR["Enrichment<br/>time, pod, GPU"]
            SNK["Sinks<br/>JSONL, metrics"]
        end
        MS --> LIB --> GPU
        LIB -. "calls observed" .-> UP --> BPFP --> RB
        LOAD -. "loads and attaches" .-> BPFP
        RB --> RD --> ENR --> SNK
    end

    subgraph META["Cluster metadata"]
        KAPI["Kubernetes API / kubelet<br/>PodResources"]
    end

    subgraph ANALYSIS["Analysis (any OS)"]
        EVF[("events.jsonl")]
        STF[("stages.json")]
        ADP["inference-perf adapter"]
        CLI["gapscope analyze"]
        RES[("Per-stage results JSON")]
        RPT["HTML report"]
    end

    subgraph OBS["Observability"]
        PROM["Prometheus / Grafana"]
    end

    IP -- "HTTP load" --> MS
    IP -- "stage reports" --> ADP --> STF
    KAPI --> ENR
    SNK --> EVF
    SNK --> PROM
    EVF --> CLI
    STF --> CLI
    CLI --> RES --> RPT

    classDef done fill:#d4edda,stroke:#28a745,color:#000
    classDef draft fill:#fff3cd,stroke:#d39e00,color:#000
    classDef planned fill:#f0f0f0,stroke:#888,stroke-dasharray: 5 5,color:#000
    classDef external fill:#e7f1ff,stroke:#2f6fdb,color:#000

    class CLI,EVF,STF,RES done
    class BPFP draft
    class LOAD,RD,ENR,SNK,ADP,RPT,PROM planned
    class IP,MS,LIB,GPU,KAPI,UP,RB external
```

| Color | Meaning | Components |
|---|---|---|
| Green | Implemented and unit-tested | `gapscope analyze`, `events.jsonl`, `stages.json`, results JSON |
| Amber | Written, not yet compiled or run | eBPF programs |
| Grey dashed | Planned | Agent (loader, reader, enrichment, sinks), inference-perf adapter, HTML report, Prometheus export |
| Blue | External or kernel-provided; not built by GapScope | inference-perf, model server, CUDA libraries, GPU, Kubernetes API, uprobe mechanism, ring buffer |

### 5.2 Collection and analysis halves

GapScope has two halves that meet at a file format.

```mermaid
flowchart TB
    subgraph Collect[Collection half - Linux, privileged]
        BPF[eBPF programs<br/>uprobes / uretprobes]
        RB[(Ring buffer)]
        AG[Go agent<br/>cilium/ebpf]
        META[Metadata resolver<br/>cgroup to pod, GPU]
        BPF --> RB --> AG
        META --> AG
    end
    subgraph Analyze[Analysis half - any OS]
        EV[events.jsonl]
        ST[stages.json]
        ANL[analyze package]
        RES[Per-stage results JSON]
        EV --> ANL
        ST --> ANL
        ANL --> RES
    end
    AG --> EV
```

| Half | Needs | State |
|---|---|---|
| Analysis | Go only | **[Implemented]** and unit-tested |
| Collection | Linux with BTF, clang, libbpf, `CAP_BPF`/`CAP_PERFMON`, NVIDIA driver | BPF C **[Written, unverified]**; agent **[Planned]** |

The contract between halves is `events.jsonl` ([section 7](#7-data-model)). Anything that
produces that format (the agent, a replay tool, the mock generator) can feed the analyzer.

## 6. Component design

### 6.1 eBPF programs **[Written, unverified]**

File: [`bpf/gapscope.bpf.c`](../bpf/gapscope.bpf.c). License `GPL` (required for GPL-only
BPF helpers). Built with CO-RE using `vmlinux.h` generated from the node's BTF.

Programs and probe points:

| Program | Type | Attach target |
|---|---|---|
| `trace_launch_enter` | uprobe | `cudaLaunchKernel` entry |
| `trace_launch_exit` | uretprobe | `cudaLaunchKernel` return |
| `trace_sync_enter` | uprobe | `cudaStreamSynchronize` entry |
| `trace_sync_exit` | uretprobe | `cudaStreamSynchronize` return |

Maps:

| Map | Type | Key | Value | Purpose |
|---|---|---|---|---|
| `launch_start` | HASH, 16384 | `pid_tgid` (u64) | start timestamp (u64) | pairs entry with return for launches |
| `sync_start` | HASH, 16384 | `pid_tgid` (u64) | start timestamp (u64) | same for syncs |
| `events` | RINGBUF, 16 MiB | n/a | `struct event` | delivers records to userspace |

Record layout (`struct event`, 40 bytes):

| Field | Type | Meaning |
|---|---|---|
| `ts_ns` | u64 | monotonic start time (`bpf_ktime_get_ns`) |
| `dur_ns` | u64 | return time minus start time |
| `cgroup_id` | u64 | `bpf_get_current_cgroup_id()`, resolved to pod in userspace |
| `pid`, `tid` | u32, u32 | from `pid_tgid` |
| `kind` | u32 | `1` launch, `2` sync |
| `_pad` | u32 | alignment |

Flow per call: entry stores `ktime` in a hash map keyed by `pid_tgid`; return looks it up,
reserves a ring buffer slot, fills the record, submits, and deletes the map entry. A missing
start entry (probe attached mid-call) is ignored. A full ring buffer drops the event
(the reserve fails and nothing is emitted); a drop counter is **[Planned]**.

Design notes to validate on a GPU node:

- **Which symbols to hook.** PyTorch and some frameworks statically link the CUDA runtime,
  so `libcudart.so` may not export the symbol in the process. The driver library
  (`libcuda.so`: `cuLaunchKernel`, `cuLaunchKernelEx`, `cuStreamSynchronize`) is always
  dynamic and is called by the runtime, so it is a more robust target. Decision pending
  (see [ADR-006](#adr-006-hook-point-runtime-vs-driver-api)).
- **CUDA graphs.** vLLM and similar engines replay CUDA graphs for decode. A graph launch
  (`cudaGraphLaunch` / `cuGraphLaunch`) replaces many kernel launches with one call, so the
  probe set must include it or launch gaps will be undercounted. This is a **known gap** in
  the current program.
- **Other blocking calls.** `cudaDeviceSynchronize`, `cudaEventSynchronize` and synchronous
  `cudaMemcpy` also block the host and should be added.
- **Return probes.** uretprobes rewrite the return address and add overhead. An entry-only
  mode (gap = interval between entries, duration unknown) is a fallback if uretprobes prove
  costly or unsafe for a target runtime.

### 6.2 Go agent **[Planned]**

A single binary run by the DaemonSet. Responsibilities:

```mermaid
flowchart LR
    DISC[Target discovery<br/>scan /proc, containers] --> ATT[Attach probes<br/>per library path]
    ATT --> READ[Ring buffer reader]
    READ --> ENR[Enrichment<br/>time + pod + GPU]
    ENR --> SINK[Sinks<br/>JSONL file, metrics]
    CTRL[Control API<br/>start / stop / window] --> READ
```

| Responsibility | Design |
|---|---|
| Target discovery | Scan `/proc/*/maps` for processes that map `libcuda.so`/`libcudart.so`; watch process exec events to catch late starters. Resolve library paths through `/proc/<pid>/root/` so the container's filesystem is used, not the host's. |
| Attach | `cilium/ebpf` `link.OpenExecutable(path).Uprobe(symbol, prog, nil)`. Cache by library build-ID so identical images attach once per node. |
| Read | `ringbuf.NewReader`, one goroutine, batch decode into a bounded channel. |
| Enrichment | Convert monotonic to wall-clock time; map `cgroup_id` to pod/container; map process to GPU ([section 10](#10-time-identity-and-attribution)). |
| Sinks | Append `events.jsonl` (rotated) and expose Prometheus metrics. |
| Control | Optional endpoint to mark a collection window; otherwise run continuously and let the analyzer slice by stage. |
| Self-protection | Hard limits on map sizes, channel depth and file size; drop and count rather than block or grow. |

### 6.3 Analyzer **[Implemented]**

Package [`internal/analyze`](../internal/analyze/analyze.go). Pure functions over in-memory
slices; no I/O besides the two readers (`events.Read`, `analyze.ReadStages`). Algorithm is in
[section 8](#8-analysis-algorithm).

### 6.4 CLI **[Implemented]**

[`cmd/gapscope/main.go`](../cmd/gapscope/main.go).

| Command | Flags | Behavior |
|---|---|---|
| `gapscope analyze` | `--events` (required), `--stages` (required), `--min-gap` (default `1ms`) | Reads both files, prints a JSON array of stage results to stdout. |
| `gapscope mock` | `--out-dir` (default `out`) | Writes deterministic `events.jsonl` and `stages.json`. |

Exit codes: `0` success, `1` runtime error (message prefixed `gapscope:` on stderr),
`2` usage error.

### 6.5 Mock generator **[Implemented]**

[`internal/mock`](../internal/mock/mock.go) produces a repeatable scenario so the pipeline
can be developed and tested without GPUs:

- Base time `1_700_000_000` (Unix seconds), one pod `vllm-0` in namespace `inference`, GPU `GPU-0`.
- Three stages, 2 s each: `stage_0`, `stage_1`, `stage_2`.
- A launch every 1 ms with a 20 µs call duration.
- A 200 µs sync every 50 launches.
- In `stage_1` only: an extra 15 ms host stall every 100 launches.

Expected result (and asserted by a test): `stage_0` and `stage_2` have zero gaps at the
default threshold; `stage_1` has 17 gaps, total about 271.66 ms, gap fraction about 0.136,
gap p99 about 15.98 ms.

### 6.6 Helm chart **[Written, unverified at runtime]**

[`deploy/helm/gapscope`](../deploy/helm/gapscope). Passes `helm lint` and renders with
`helm template`. Defines a DaemonSet with `hostPID: true`, a privileged container, and
host mounts for `/sys/kernel/debug` and `/sys/fs/bpf`. The image
`ghcr.io/mercadoalex/gapscope` is **not published**. See [section 13](#13-security-model)
for narrowing privileges.

### 6.7 Planned components

| Component | Purpose | Phase |
|---|---|---|
| inference-perf adapter | Derive `stages.json` from inference-perf output | 3 |
| HTML report generator | Timeline, per-stage tables, flame graphs | 3 |
| Stack capture | CPU stacks at long gaps (native, then Python) | 2 |
| NCCL probes | Collective timing for multi-GPU | 4 |
| Prometheus exporter | Gap and sync metrics with pod/GPU labels | 2 |

## 7. Data model

### 7.1 Event (`events.jsonl`, one JSON object per line)

| Field | Type | Required | Meaning |
|---|---|---|---|
| `ts_unix_ns` | int64 | yes | Wall-clock start of the call, nanoseconds since the Unix epoch |
| `dur_ns` | int64 | yes | Call duration in nanoseconds (0 if unknown) |
| `kind` | string | yes | `launch` or `sync`; other values are parsed but ignored by the analyzer |
| `namespace` | string | no | Kubernetes namespace; part of the grouping key |
| `pod` | string | yes | Pod name; part of the grouping key |
| `gpu` | string | yes | GPU identifier (index or UUID); part of the grouping key |

Parsing rules ([`events.Read`](../internal/events/events.go)): blank lines are skipped; a
malformed line returns an error naming the line number; lines up to 1 MiB are accepted.

Example:

```json
{"ts_unix_ns":1700000000000000000,"dur_ns":20000,"kind":"launch","namespace":"inference","pod":"vllm-0","gpu":"GPU-0"}
```

### 7.2 Stage (`stages.json`, a JSON array)

| Field | Type | Meaning |
|---|---|---|
| `name` | string | Label echoed into the result |
| `start_unix_ns` | int64 | Inclusive start of the window |
| `end_unix_ns` | int64 | Exclusive end of the window |

### 7.3 Result (stdout of `analyze`)

An array with one entry per stage, in input order.

| Field | Meaning |
|---|---|
| `name` | Stage name |
| `window_ns` | `end - start` |
| `groups[]` | One entry per (namespace, pod, GPU) that had events in the window, sorted by namespace, pod, GPU |

Group fields:

| Field | Meaning |
|---|---|
| `launches` | Number of launch events in the stage |
| `gaps` | Number of launch gaps at or above `--min-gap` |
| `gap_total_ns` | Sum of those gaps |
| `gap_fraction` | `gap_total_ns / window_ns` (0 if the window is 0) |
| `gap_p99_ns` | Nearest-rank 99th percentile of counted gaps (0 if none) |
| `syncs` | Number of sync events |
| `sync_total_ns` | Sum of sync durations |
| `sync_p99_ns` | Nearest-rank 99th percentile of sync durations |

Time unit everywhere is nanoseconds. `gap_fraction` is a ratio, not a percentage.

## 8. Analysis algorithm

Implemented in `analyze.Analyze` and `summarize`.

```mermaid
flowchart TD
    A[For each stage] --> B[Select events with start in start inclusive, end exclusive]
    B --> C[Group by namespace, pod, GPU]
    C --> D[Sort each group by start time]
    D --> E{Event kind}
    E -- launch --> F["If previous launch exists:<br/>gap = start - previous end<br/>count if gap at least min-gap and above 0"]
    F --> G[previous end = start + duration]
    E -- sync --> H[Accumulate count, total, durations]
    G --> I[Compute fraction and p99s]
    H --> I
```

Definitions:

- **Launch gap** = `launch[i].ts - (launch[i-1].ts + launch[i-1].dur)` within one group and
  one stage, counted only if `>= min_gap` and `> 0`.
- **Gap fraction** = sum of counted gaps divided by the stage window length.
- **Percentile** = nearest-rank: sorted ascending, index `ceil(p/100 * n) - 1`, clamped at 0.

Properties and edge cases:

| Case | Behavior |
|---|---|
| Event start outside every stage | Ignored |
| First launch in a stage | No previous launch, so no gap |
| Gap spanning a stage boundary | Not counted; each stage is analyzed in isolation |
| Overlapping launches (gap `<= 0`) | Not counted as a gap |
| Multiple threads or streams in one pod/GPU | Merged into one timeline; interleaving can hide real gaps (see limitations) |
| Zero events in a stage | Stage appears with an empty `groups` array |
| `min_gap = 0` | Any positive gap counts, including tiny ones |
| Previous end | Taken from the previous launch in sorted order, not the maximum end so far |

Complexity: for each stage the analyzer scans all events, so `O(S * E)` plus sorting. This
is fine for tens of thousands of events and a handful of stages. A single-pass or
pre-sorted binary-search approach is a straightforward optimization once real volumes exist.

## 9. Kubernetes deployment architecture

```mermaid
flowchart TB
    subgraph Node[GPU node]
        subgraph Pods[Workload pods]
            P1[vllm-0]
            P2[vllm-1]
        end
        subgraph Agent[GapScope DaemonSet pod]
            A[agent container<br/>privileged, hostPID]
        end
        K[(Host kernel<br/>eBPF, BTF)]
        FS["/proc, /sys/fs/cgroup, /sys/fs/bpf"]
        A --> K
        A --> FS
        P1 & P2 --> K
    end
    API[Kubernetes API / kubelet] --> A
    A --> PM[Prometheus]
    A --> VOL[(events.jsonl on volume or object storage)]
```

Requirements on the node:

| Requirement | Why |
|---|---|
| Linux kernel with BTF (`/sys/kernel/btf/vmlinux`), 5.8+ recommended for ring buffer | CO-RE and `BPF_MAP_TYPE_RINGBUF` |
| cgroup v2 preferred | Stable `cgroup_id` to pod mapping |
| NVIDIA driver and container runtime installed | The CUDA libraries to hook |
| Agent capabilities | `CAP_BPF`, `CAP_PERFMON`, `CAP_SYS_PTRACE` (read other processes' maps); `CAP_SYS_ADMIN` on older kernels |

Scheduling: one agent per GPU node via `nodeSelector` (values-driven; GKE and the NVIDIA GPU
Operator label GPU nodes). Rollout: `RollingUpdate`; agents are stateless apart from local
files.

Development topology: edit on a laptop, build and run on a Linux VM or single GPU instance
(for example one NVIDIA L4 on GCP `g2-standard-8` or AWS `g6.xlarge`). eBPF does not run on
macOS.

## 10. Time, identity and attribution

### 10.1 Time

eBPF timestamps are monotonic (`CLOCK_MONOTONIC` via `bpf_ktime_get_ns`). The analyzer
needs wall-clock time to align with inference-perf. The agent will compute an offset at
startup and refresh it periodically:

```
offset = clock_realtime_ns - clock_monotonic_ns   (sampled back to back)
ts_unix_ns = ts_ns + offset
```

Alignment quality depends on clock sync between the load generator and the node. Both
should use NTP or chrony; expected error is small relative to multi-second stages but
matters for sub-second stages. Stage boundaries should have a small guard margin.

### 10.2 Pod identity

`cgroup_id` from BPF equals the cgroup directory's inode on cgroup v2. The agent builds a
map from container cgroup directories under `/sys/fs/cgroup/kubepods...` to
`(namespace, pod, container)` using the CRI runtime or the kubelet pod list for the node,
refreshing on pod add/remove events. Unknown cgroups are labelled `unknown` rather than dropped.

### 10.3 GPU identity

A launch probe does not say which device was used. Practical approach per process:

1. Most inference engines use one GPU per process (tensor-parallel ranks are separate
   processes), so a process maps to one GPU for its lifetime.
2. Resolve it from the kubelet **PodResources** API (device IDs allocated to each
   container) combined with the process's `CUDA_VISIBLE_DEVICES`/`NVIDIA_VISIBLE_DEVICES`.
3. For multi-device processes, add a probe on `cudaSetDevice` and track current device
   per thread. **[Planned]**

### 10.4 Stage identity

Stages are provided externally as time windows. GapScope does not need to be told which
request belongs to which stage; the window is the join key.

## 11. Integration with inference-perf

What the inference-perf documentation states about its output: it writes
`stage_N_lifecycle_metrics.json`, `summary_lifecycle_metrics.json`,
`per_request_lifecycle_metrics.json`, BR0.2 YAML partials and Prometheus data, and stage
reports are written when each stage ends.

What is **not confirmed** in the reports documentation: explicit stage start and end
timestamps. The current design therefore uses an explicit `stages.json`.

Integration options, in order of effort:

| Option | How | Effort |
|---|---|---|
| A. Manual windows | Operator writes `stages.json` from the configured `load.stages` durations and the run start time | Works today |
| B. Per-request timestamps | Derive each stage's window from min/max request timestamps in `per_request_lifecycle_metrics.json` once the exact field names are verified | Low |
| C. Prometheus runtime metrics | Use inference-perf's runtime `/metrics` and time series to find stage boundaries | Medium |
| D. Report writer | Emit a sibling `gapscope.partial.stage_N.yaml` designed to merge with BR0.2 partials | Medium, after B |

The output is intentionally a separate file per run, so inference-perf needs no changes.

## 12. Performance and overhead

Costs and mitigations:

| Source | Estimate / risk | Mitigation |
|---|---|---|
| uprobe + uretprobe per CUDA call | Typically microseconds per hit; two hits per call. Engines can issue tens of thousands of launches per second, so overhead is not negligible | Measure early; entry-only mode; in-kernel aggregation; sampling |
| Ring buffer volume | One 40-byte record per call | 16 MiB buffer; agent drains continuously; drop counter |
| Agent CPU | Decode + JSON + enrichment | Batching, binary intermediate format, resource limits |
| Disk | `events.jsonl` size grows with call rate | Rotation, optional aggregation-only mode |

These numbers are **estimates, not measurements**. Phase 1 must benchmark with and without
GapScope on the same workload and publish the delta.

Scaling options if per-event delivery is too heavy:

1. **Aggregate in BPF.** Keep per-(cgroup) histograms of gap and sync durations in BPF maps
   and read them every second. Loses per-event stacks but cuts volume by orders of magnitude.
2. **Threshold emission.** Emit events only when a gap or sync exceeds a threshold, keep
   counters for the rest.
3. **Sampling.** Probe a fraction of calls.

## 13. Security model

| Aspect | Position |
|---|---|
| Privilege | The agent needs powerful capabilities. Prefer granting specific capabilities over `privileged: true`; the chart currently uses `privileged: true` for simplicity and should be narrowed in Phase 2. |
| Pod Security Standards | A privileged `hostPID` pod violates `baseline` and `restricted`. The namespace must be labelled to allow it; document this clearly. |
| Data sensitivity | Events contain pod names and timings, not request content. Stack traces (planned) can reveal file paths and function names; treat as sensitive. |
| No payload access | GapScope never reads HTTP bodies, prompts or model outputs. |
| Supply chain | Pin the image by digest; sign releases; embed the BPF object in the binary. |
| Blast radius | eBPF verifier constrains the programs, but the agent itself runs with broad privileges, so keep it small, read-only toward workloads, and free of network listeners except metrics. |

## 14. Failure modes and degradation

| Failure | Detection | Behavior |
|---|---|---|
| Kernel lacks BTF or ring buffer | Startup check | Exit with a clear message; chart readiness stays false |
| Target library or symbol not found | Attach error | Log per process, count `attach_failures_total`, continue for other targets |
| Statically linked CUDA runtime | Symbol lookup fails in `libcudart` | Fall back to driver API hooks (ADR-006) |
| Ring buffer full | `bpf_ringbuf_reserve` returns NULL | Event dropped; drop counter **[Planned]**; analyzer results marked incomplete when drops occur |
| Process exits mid-call | Missing return probe | Stale entry in start map; map is bounded, LRU eviction recommended |
| Clock step (NTP jump) | Offset drift check | Recompute offset; flag affected interval |
| Unknown cgroup | Lookup miss | Event kept with `pod: unknown` |
| Analyzer input malformed | Parse error | Command exits 1 with line number |

Principle: partial data is labelled partial; the tool never fabricates zeros for missing data.

## 15. Known limitations

1. **Host view only.** A launch gap shows the host did not submit work. It does not prove the
   device was idle, because queued work may still be executing. Device-side confirmation needs
   CUPTI or DCGM data.
2. **CUDA graphs** collapse many launches into one call, so launch counts and gaps need
   graph-launch probes to be meaningful for engines that use graphs.
3. **Multi-thread / multi-stream merging** can mask gaps; per-stream or per-thread analysis
   is a future option.
4. **Static CUDA runtime** may hide `cudaLaunchKernel` from `libcudart.so` probes.
5. **Driver and library versions** change symbols and behavior; detect at attach time.
6. **Return probes** are costly and unsafe for some runtimes.
7. **Stage alignment** depends on clock sync and on correct stage windows.
8. **Linux only** for collection; analysis runs anywhere.
9. **Single vendor:** NVIDIA CUDA only.
10. **Event timestamps** in the mock are idealized; real data will be noisier.

## 16. Testing strategy

| Level | What | State |
|---|---|---|
| Unit | Gap counting, stage windowing, overlap handling, sync stats; event parsing and error line numbers | **[Implemented]** (`internal/analyze`, `internal/events`) |
| Scenario | Mock stage with a stall must yield a larger gap fraction than clean stages | **[Implemented]** (`internal/mock`) |
| CLI end to end | `make demo` | **[Implemented]** manual |
| Chart | `helm lint`, `helm template` | **[Implemented]** manual |
| BPF compile | `make vmlinux bpf` on Linux | **[Planned]** |
| BPF verifier load | Load on kernels 5.15 and 6.x in CI (privileged runner) | **[Planned]** |
| Synthetic CUDA | Controlled loop with known sleeps between launches; assert measured gap within tolerance | **[Planned]** Phase 1 |
| Integration | vLLM + inference-perf on one GPU, injected CPU throttling, expect attribution | **[Planned]** Phase 2 |
| Overhead | A/B throughput and latency with and without the agent | **[Planned]** Phase 1 |
| Compatibility matrix | Driver versions, CUDA versions, PyTorch builds, Python versions | **[Planned]** |

Planned gap-detection validation: run a CUDA loop that sleeps a known 5 ms between launches
and confirm GapScope reports gaps near 5 ms plus call time.

## 17. Repository layout

```
.
├── bpf/gapscope.bpf.c            eBPF programs (CO-RE)
├── cmd/gapscope/main.go          CLI: analyze, mock
├── internal/
│   ├── events/                   Event type + JSONL reader (+ tests)
│   ├── analyze/                  Stage-window gap analysis (+ tests)
│   └── mock/                     Deterministic synthetic scenario (+ test)
├── deploy/helm/gapscope/         DaemonSet chart skeleton
├── docs/
│   ├── ARCHITECTURE.md           this document
│   └── OVERVIEW_FOR_STAKEHOLDERS.md
├── Makefile                      build, test, vet, demo, vmlinux, bpf
└── README.md
```

Package rules: `events` has no internal dependencies; `analyze` depends on `events`; `mock`
depends on both; `cmd` depends on all. The scenario test lives in `mock` (not `analyze`)
to avoid an import cycle.

## 18. Roadmap with acceptance criteria

| Phase | Deliverable | Acceptance criteria |
|---|---|---|
| 0. Scaffold (done) | Analyzer, mock, CLI, BPF draft, chart skeleton, docs | `go test ./...` passes; `make demo` shows stall in `stage_1` |
| 1. Prove collection | Compile and load BPF on a GPU node; CUDA loop validation; overhead A/B | Known 5 ms sleep reported within agreed tolerance; overhead documented; symbol strategy decided (ADR-006) |
| 2. Agent | Go agent, time conversion, cgroup-to-pod, GPU mapping, Prometheus metrics, graph-launch and extra sync probes, CPU stacks at long gaps, narrowed privileges | DaemonSet runs on a GKE or EKS GPU node; events labelled with correct pod and GPU; drops counted |
| 3. Benchmark integration | inference-perf adapter, HTML report, validated vLLM scenarios | A run with injected CPU throttling is attributed correctly in the report |
| 4. Scale and depth | NCCL probes, Python stack unwinding, multi-GPU stragglers, in-kernel aggregation, compatibility matrix | Straggler rank identified in a tensor-parallel test |

## 19. Architecture decision records

### ADR-001: Split collection and analysis behind a file format
**Decision:** `events.jsonl` + `stages.json` are the contract. **Why:** collection needs Linux
and root; analysis should be testable anywhere and replayable. **Consequence:** JSONL is
verbose; a binary format can be added behind the same schema later.

### ADR-002: Go for the agent and analyzer
**Decision:** Go with `cilium/ebpf`. **Why:** mature pure-Go BPF loader, easy static
binaries, strong Kubernetes ecosystem fit. **Alternative:** Rust with `aya`; viable, not
evaluated further.

### ADR-003: CO-RE with ring buffer
**Decision:** CO-RE objects and `BPF_MAP_TYPE_RINGBUF`. **Why:** one object across kernels,
ordered, efficient delivery. **Consequence:** requires BTF and a kernel with ring buffer
support; older kernels would need perf buffers.

### ADR-004: Host-side signal, named honestly
**Decision:** report "launch gap" and "sync wait", not "GPU idle". **Why:** eBPF cannot see
the device. **Consequence:** pair with CUPTI/DCGM later for confirmation.

### ADR-005: Stage windows supplied externally
**Decision:** analyzer takes explicit time windows. **Why:** the inference-perf docs do not
confirm stage timestamps in the stage reports; avoiding a guessed schema. **Consequence:**
adapter work is deferred to Phase 3.

### ADR-006: Hook point: runtime vs driver API
**Status:** open. **Options:** (a) `libcudart.so` `cudaLaunchKernel` (simple, may be
statically linked into frameworks); (b) `libcuda.so` `cuLaunchKernel`/`cuLaunchKernelEx`
(always dynamic, lower level, more call sites); (c) both. **Plan:** test against vLLM
containers in Phase 1 and choose based on which symbols actually fire.

### ADR-007: Return probes vs entry-only
**Status:** open. **Why it matters:** return probes give duration but add overhead and risk.
**Plan:** measure in Phase 1; keep entry-only as a configurable mode (duration reported as 0,
gap becomes interval between entries).

### ADR-008: Per-event delivery vs in-kernel aggregation
**Decision for v1:** per-event delivery (richer, easier to debug). **Revisit** if overhead
measurements exceed budget.

## 20. Open questions

1. Which hook point (runtime or driver) fires reliably for vLLM, SGLang and TGI images?
2. What is the measured overhead at realistic launch rates, with and without CUDA graphs?
3. How should CUDA graph launches be counted so gaps remain comparable across engines?
4. Which field in inference-perf output gives authoritative stage start and end times?
5. Preferred storage for events: node-local volume, object storage, or only aggregates?
6. Which Kubernetes platforms are in the support matrix (GKE, EKS, on-prem, Bottlerocket)?
7. What overhead budget is acceptable for continuous (non-benchmark) operation?
8. Is a per-thread or per-stream timeline required to avoid merged-timeline masking?
9. Is Perl or Python stack attribution wanted at all, or only native frames at first?

## 21. Glossary

| Term | Meaning |
|---|---|
| eBPF | Linux mechanism to run small verified programs in the kernel to observe events safely |
| uprobe / uretprobe | eBPF hooks on a user-space function's entry / return |
| CO-RE | "Compile once, run everywhere": BPF programs that adapt to kernel structure differences using BTF |
| BTF | Kernel type information used by CO-RE |
| Ring buffer | Shared kernel-to-user queue for BPF events |
| CUDA runtime / driver | NVIDIA libraries applications use to run work on GPUs |
| Kernel (GPU) | A function executed on the GPU; "launch" submits it |
| CUDA graph | A recorded sequence of GPU work launched with a single call |
| Stream | An ordered queue of GPU work |
| Launch gap | Host-side time between the end of one launch call and the start of the next |
| Sync wait | Time the host spent blocked waiting for GPU work to finish |
| Stage | One load level / time window in a benchmark run |
| TTFT / ITL / TPOT | Time to first token / inter-token latency / time per output token |
| Goodput | Throughput of requests that met their latency targets |
| cgroup | Linux grouping used by containers; used here to identify pods |
| DaemonSet | Kubernetes workload that runs one pod per node |
| NCCL | NVIDIA library for multi-GPU communication |
| CUPTI / DCGM | NVIDIA tools for device-side profiling and monitoring |
