<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/gapscope-mascot-dark.svg">
    <img src="docs/assets/gapscope-mascot.svg" alt="GapScope mascot: a camel-bee wearing scope goggles inside a hexagon" width="220">
  </picture>
</p>

<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/gapscope-wordmark-dark.svg">
    <img src="docs/assets/gapscope-wordmark.svg" alt="GapScope: The Gap Between Your GPU and Your Code" width="420">
  </picture>
</h1>

GapScope is an eBPF-based, Kubernetes-native tool that finds host-side idle gaps in
CUDA kernel submission and attributes them to a benchmark stage, pod and GPU. It is
designed to sit next to [inference-perf](https://github.com/kubernetes-sigs/inference-perf):
inference-perf tells you *what* got slower in a stage, GapScope aims to tell you *why*.

## Status: early scaffold

| Part | State |
|---|---|
| Stage-window analyzer (`gapscope analyze`) | Working, unit-tested |
| Synthetic event generator (`gapscope mock`) | Working |
| eBPF program (`bpf/gapscope.bpf.c`) | Written, **not yet compiled or run** (needs Linux + BTF) |
| Go agent that loads the BPF object, converts timestamps, maps cgroup to pod/GPU | **Not written** |
| inference-perf report adapter | **Not written** (the analyzer takes an explicit `stages.json`) |
| Helm chart (`deploy/helm/gapscope`) | Skeleton; `helm lint` and `helm template` pass, not deployed, image not published |

## Documentation

- [Architecture](docs/ARCHITECTURE.md): detailed design, data model, algorithm, security, roadmap, ADRs.
- [Overview for stakeholders](docs/OVERVIEW_FOR_STAKEHOLDERS.md): non-technical summary, status, risks, FAQ.

## Try it (any OS, no GPU)

```sh
make test
make demo
```

`make demo` generates three synthetic 2 s stages for one pod/GPU, where `stage_1` has a
15 ms host stall every 100 launches, and prints per-stage launch-gap and sync statistics.
`stage_1` shows a gap fraction of about 0.14; the clean stages show 0.

## Input formats

`events.jsonl`, one object per line:

```json
{"ts_unix_ns":1700000000000000000,"dur_ns":20000,"kind":"launch","namespace":"inference","pod":"vllm-0","gpu":"GPU-0"}
```

`kind` is `launch` or `sync`. Timestamps are wall-clock nanoseconds.

`stages.json`:

```json
[{"name":"stage_0","start_unix_ns":1700000000000000000,"end_unix_ns":1700000002000000000}]
```

## Limits to keep in mind

- A **launch gap** is host-side: the time between the end of one `cudaLaunchKernel` call
  and the start of the next, per pod and GPU. It does not prove the device was idle; that
  needs CUPTI/DCGM data.
- Launches from several threads or streams of one pod/GPU are merged, so overlapping
  launches are ignored rather than counted as gaps.
- eBPF cannot see inside the GPU. It sees how the host drives it.

## Roadmap

1. Compile and load `bpf/gapscope.bpf.c` on a Linux GPU node; validate with a plain CUDA/PyTorch loop.
2. Go agent (`cilium/ebpf`): attach to `libcudart`, convert monotonic to wall-clock time, resolve cgroup to pod and GPU UUID.
3. CPU stack capture at each gap; Python stack unwinding for vLLM.
4. Adapter for inference-perf per-stage reports; HTML report.
5. NCCL timing for multi-GPU runs.

## Requirements for the eBPF side

Linux kernel with BTF (`/sys/kernel/btf/vmlinux`), clang, libbpf headers, `bpftool`,
and a privileged DaemonSet with `hostPID`.

## License

- Go code, docs and brand assets: [Apache License 2.0](LICENSE).
- eBPF program (`bpf/`): [GPL-2.0-only](LICENSES/GPL-2.0-only.txt). The kernel requires BPF programs that use GPL-only helpers to be GPL-compatible, so this file is licensed separately (the same split Cilium uses).
