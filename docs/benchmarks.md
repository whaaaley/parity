# Benchmarks

[Back to the README](../README.md#performance)

## Go benchmarks

Run the Go benchmark from the repository root:

```sh
go test ./src/check -run '^$' -bench BenchmarkWorkspace -benchmem -cpu=2
```

`BenchmarkWorkspace` loads the config and answers, compares a template and project of 10 or 100 files, and computes coverage, all in one process.
`scripts/bench` instead times `parity check` on real projects, each run a fresh process.
It names each project by its folder, so it refuses two whose folders share a name.

## Comparison with GNU diff and Copier

`scripts/bench-compare` times parity's newest tag against the `diff` and `copier` on your `PATH`:

```sh
BENCH_RUNS=20 scripts/bench-compare
```

It writes `results.json`, `results-time.svg` and `results-memory.svg`, and needs git and GNU time, which macOS names `gtime`.
It makes a template of 1,000 files and a project from it in which 10 files changed, and every run must name those 10 files and no other, or the benchmark stops.
Each round runs the tools in turn, first to time them and then again under GNU time to read the peak memory of their largest process, and the first three rounds are not counted.

It refuses to start while the one-minute load is above 1.5, unless `BENCH_ANY_LOAD=1` is set; `results.json` records the load.

`scripts/compared` tries the rows of the README's comparison table on the same tools.
It prints each command that behaves another way, and exits 1 when there is one.
