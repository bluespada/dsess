# Benchmark results

Recorded 2026-12-10 on host CheyTac, AMD Ryzen 7 5825U with Radeon Graphics, linux/amd64, go1.27.5-X:nodwarf5.

Command:

```
go test -run '^$' -bench . -benchmem -benchtime=100x ./benchmarks/
```

Fixture: 10,000 cells built deterministically before the timer starts.

- BenchmarkAppendMemory_FR034-16: 8968 ns/op, 2798 B/op, 29 allocs/op
- BenchmarkGetMemory_FR034-16: 457.9 ns/op, 63 B/op, 2 allocs/op
- BenchmarkFindTextMemory_FR034-16: 32205631 ns/op, 14671233 B/op, 85182 allocs/op
- BenchmarkAppendDurable_FR034-16: 15628 ns/op, 3199 B/op, 28 allocs/op
- BenchmarkGetDurable_FR034-16: 672.4 ns/op, 63 B/op, 2 allocs/op

Targets from PRD 001:

- In-memory Get under 100 microseconds per operation: met at 457.9 ns/op
- In-memory text Find under 50 milliseconds per query: met at 32.2 ms/op
