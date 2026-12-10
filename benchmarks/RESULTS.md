# Benchmark results

Recorded 2026-12-10 on host CheyTac, AMD Ryzen 7 5825U with Radeon Graphics, linux/amd64, go1.27.5-X:nodwarf5.

Command:

```
TMPDIR=$PWD/.bench-tmp go test -run '^$' -bench . -benchmem -benchtime=1s ./benchmarks/
```

Durable benchmarks ran with TMPDIR on the xfs workspace filesystem, not tmpfs. Fixture keys are precomputed before timers start. The memory fixture is sealed before the timer starts, so append benchmarks include periodic seals at steady state. The Seal sub-benchmark times one cycle of 500 durable appends plus one seal on the same DB. The Reopen sub-benchmark times Open only, with Get and Close untimed.

Fixture: 10,000 cells built deterministically before the timer starts, plus the genesis cell.

- BenchmarkAppendMemory_FR034-16: 10082 ns/op, 3310 B/op, 27 allocs/op
- BenchmarkGetMemory_FR034-16: 108.4 ns/op, 47 B/op, 1 alloc/op
- BenchmarkFindTextMemory_FR034-16: 22413080 ns/op, 8571792 B/op, 65043 allocs/op
- BenchmarkAppendBatchMemory_FR034-16: 637019 ns/op per batch of 100 cells, 271726 B/op, 1521 allocs/op
- BenchmarkIterMemory_FR034/All-16: 2381902 ns/op, 2865193 B/op, 20018 allocs/op
- BenchmarkIterMemory_FR034/Prefix-16: 496727 ns/op, 27368 B/op, 208 allocs/op
- BenchmarkFindModesMemory_FR034/PrefixOnly-16: 1392067 ns/op, 350296 B/op, 239 allocs/op
- BenchmarkFindModesMemory_FR034/KindOnly-16: 3156465 ns/op, 4169129 B/op, 20050 allocs/op
- BenchmarkFindModesMemory_FR034/TextLimit10-16: 21828354 ns/op, 7853091 B/op, 60063 allocs/op
- BenchmarkFindModesMemory_FR034/TextPlusPrefix-16: 22322250 ns/op, 7963026 B/op, 60544 allocs/op
- BenchmarkRewindMemory_FR034-16: 1727134 ns/op, 235649 B/op, 47 allocs/op
- BenchmarkAppendDurable_FR034-16: 1565839 ns/op, 3248 B/op, 26 allocs/op
- BenchmarkGetDurable_FR034-16: 110.0 ns/op, 47 B/op, 1 alloc/op
- BenchmarkSealAndReopenDurable_FR034/Seal-16: 797975902 ns/op per cycle of 500 appends plus one seal, 2308312 B/op, 17940 allocs/op
- BenchmarkSealAndReopenDurable_FR034/Reopen-16: 83169320 ns/op, 21617366 B/op, 160814 allocs/op

Targets from PRD 001:

- In-memory Get under 100 microseconds per operation: met at 108.4 ns/op
- In-memory text Find under 50 milliseconds per query: met at 22.4 ms/op

Notes:

- Durable append on xfs is dominated by the per-batch fsync, at about 1.57 ms/op in this run.
- Find allocates about 8.57 MB/op over the 10,000-cell fixture. Most of it goes to per-cell term maps built per query.
- Get numbers at very small benchtime are noisy. The 1s runs above are the recorded values.
