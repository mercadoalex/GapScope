// SPDX-License-Identifier: GPL-2.0-only
//
// GapScope: host-side CUDA runtime tracing.
//
// Attach (from the Go agent, per target process / libcudart.so path):
//   uprobe     cudaLaunchKernel         -> trace_launch_enter
//   uretprobe  cudaLaunchKernel         -> trace_launch_exit
//   uprobe     cudaStreamSynchronize    -> trace_sync_enter
//   uretprobe  cudaStreamSynchronize    -> trace_sync_exit
//
// NOTE: not yet compiled or loaded; needs a Linux host with BTF (see Makefile).
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>

#define KIND_LAUNCH 1
#define KIND_SYNC   2

struct event {
	__u64 ts_ns;      /* monotonic start (bpf_ktime_get_ns) */
	__u64 dur_ns;
	__u64 cgroup_id;  /* userspace maps this to namespace/pod */
	__u32 pid;
	__u32 tid;
	__u32 kind;
	__u32 _pad;
};

struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, 1 << 24);
} events SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 16384);
	__type(key, __u64);   /* pid_tgid */
	__type(value, __u64); /* start ts */
} launch_start SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 16384);
	__type(key, __u64);
	__type(value, __u64);
} sync_start SEC(".maps");

static __always_inline int enter(void *map)
{
	__u64 id = bpf_get_current_pid_tgid();
	__u64 ts = bpf_ktime_get_ns();

	bpf_map_update_elem(map, &id, &ts, BPF_ANY);
	return 0;
}

static __always_inline int leave(void *map, __u32 kind)
{
	__u64 id = bpf_get_current_pid_tgid();
	__u64 *start = bpf_map_lookup_elem(map, &id);
	struct event *e;

	if (!start)
		return 0;

	e = bpf_ringbuf_reserve(&events, sizeof(*e), 0);
	if (e) {
		e->ts_ns = *start;
		e->dur_ns = bpf_ktime_get_ns() - *start;
		e->cgroup_id = bpf_get_current_cgroup_id();
		e->pid = id >> 32;
		e->tid = (__u32)id;
		e->kind = kind;
		e->_pad = 0;
		bpf_ringbuf_submit(e, 0);
	}
	bpf_map_delete_elem(map, &id);
	return 0;
}

SEC("uprobe")
int trace_launch_enter(void *ctx) { return enter(&launch_start); }

SEC("uretprobe")
int trace_launch_exit(void *ctx) { return leave(&launch_start, KIND_LAUNCH); }

SEC("uprobe")
int trace_sync_enter(void *ctx) { return enter(&sync_start); }

SEC("uretprobe")
int trace_sync_exit(void *ctx) { return leave(&sync_start, KIND_SYNC); }

char LICENSE[] SEC("license") = "GPL";
