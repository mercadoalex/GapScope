.PHONY: build test vet demo vmlinux bpf

build:
	go build -o bin/gapscope ./cmd/gapscope

test:
	go test ./...

vet:
	go vet ./...

# Generate synthetic events + stages and analyze them (works on any OS).
demo: build
	./bin/gapscope mock --out-dir out
	./bin/gapscope analyze --events out/events.jsonl --stages out/stages.json

# Linux only: BTF header for CO-RE.
vmlinux:
	bpftool btf dump file /sys/kernel/btf/vmlinux format c > bpf/vmlinux.h

# Linux only: compile the eBPF object (needs clang, libbpf headers, bpf/vmlinux.h).
bpf:
	clang -O2 -g -target bpf -D__TARGET_ARCH_x86 -Ibpf -c bpf/gapscope.bpf.c -o bpf/gapscope.bpf.o
