# Benchmark results

Recorded 2026-12-10 on host CheyTac, AMD Ryzen 7 5825U with Radeon Graphics, linux/amd64, go1.27.5-X:nodwarf5, for the format v2 release.

Command:

```
go test -run '^$' -bench . -benchmem -benchtime=100x ./benchmarks/
```

This run used the bounded 100x setting on purpose. It took 33.838s for the benchmarks package. Numbers from a 100x run are noisier than numbers from a long run, especially for the cheapest operations, so read them as a shape and as gate evidence, not as precise rates. Fixture keys are precomputed before timers start where the fixture needs them. The memory fixture is sealed before the timer starts, so append benchmarks include periodic seals at steady state. The Seal sub-benchmark times one cycle of 500 durable appends plus one seal on the same DB. The Reopen sub-benchmark times Open only, with Get and Close untimed.

Fixture: 10,000 cells built deterministically before the timer starts, plus the genesis cell.

- BenchmarkAppendMemory_FR034-16: 18197 ns/op, 4352 B/op, 45 allocs/op
- BenchmarkGetMemory_FR034-16: 233.0 ns/op, 47 B/op, 1 allocs/op
- BenchmarkFindTextMemory_FR034-16: 24510950 ns/op, 8673356 B/op, 65049 allocs/op
- BenchmarkAppendBatchMemory_FR034-16: 1438235 ns/op per batch of 100 cells, 434664 B/op, 3524 allocs/op
- BenchmarkIterMemory_FR034/All-16: 2926995 ns/op, 2865192 B/op, 20018 allocs/op
- BenchmarkIterMemory_FR034/Prefix-16: 566466 ns/op, 27368 B/op, 208 allocs/op
- BenchmarkFindModesMemory_FR034/PrefixOnly-16: 2308642 ns/op, 432216 B/op, 240 allocs/op
- BenchmarkFindModesMemory_FR034/KindOnly-16: 4747624 ns/op, 4251050 B/op, 20051 allocs/op
- BenchmarkFindModesMemory_FR034/TextLimit10-16: 23875723 ns/op, 7954556 B/op, 60069 allocs/op
- BenchmarkFindModesMemory_FR034/TextPlusPrefix-16: 24638564 ns/op, 8064584 B/op, 60550 allocs/op
- BenchmarkRewindMemory_FR034-16: 2179448 ns/op, 237419 B/op, 64 allocs/op
- BenchmarkAppendDurable_FR034-16: 22561 ns/op, 4844 B/op, 44 allocs/op
- BenchmarkGetDurable_FR034-16: 268.7 ns/op, 47 B/op, 1 allocs/op
- BenchmarkSealAndReopenDurable_FR034/Seal-16: 15841069 ns/op per cycle of 500 appends plus one seal, 3093581 B/op, 26197 allocs/op
- BenchmarkSealAndReopenDurable_FR034/Reopen-16: 190843501 ns/op, 44882424 B/op, 340973 allocs/op
- BenchmarkConsume-16: 32564 ns/op, 9675 B/op, 90 allocs/op
- BenchmarkGetConsumedAware-16: 670.4 ns/op, 61 B/op, 4 allocs/op
- BenchmarkCanonicalizeContracts-16: 75926 ns/op, 18959 B/op, 105 allocs/op
- BenchmarkFork-16: 3313062 ns/op, 637463 B/op, 2301 allocs/op
- BenchmarkValidateGenesisContracts-16: 219298 ns/op, 23835 B/op, 148 allocs/op
- BenchmarkValidateGenesisMismatch-16: 220892 ns/op, 23949 B/op, 151 allocs/op
- BenchmarkComputeCellHash_FR007-16: 2378 ns/op, 824 B/op, 6 allocs/op
- BenchmarkSealCreatesUUIDLevelSegment-16: 410382 ns/op, 120379 B/op, 205 allocs/op
- BenchmarkAppendContractConformance-16: 17421 ns/op, 4886 B/op, 44 allocs/op

Targets from PRD 002 (NFR-005):

- In-memory Get under 100 microseconds per operation: met at 233.0 ns/op
- In-memory text Find under 50 milliseconds per query: met at 24.5 ms/op

Notes:

- The 100x setting keeps this run bounded and repeatable for a release audit. Get-class numbers at this setting are noisy. The 233.0 ns/op figure above is the recorded value from this run, not a long-run average.
- Find allocates about 8.67 MB/op over the 10,000-cell fixture. Most of it goes to per-cell term maps built per query.
- Durable benchmarks ran against the testing temporary directory on this host in this run. Their absolute numbers depend heavily on that filesystem and its fsync cost.
