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

It writes `results.json`, `results-time.svg` and `results-memory.svg`, and needs git, [hyperfine](https://github.com/sharkdp/hyperfine) and GNU time, which macOS names `gtime`.
It makes a template of 1,000 files and a project from it in which 10 files changed, and each tool must first name those 10 files and no other, or the benchmark stops.
hyperfine then times the tools one after the other, and GNU time reads the peak memory of their largest process over as many runs. The first three runs of each are not counted.
On Linux, the memory is read with 2 MiB huge pages turned off for every tool, since one such page more or less would move a peak by 2 MiB from run to run.

It refuses to start while the one-minute load is above 1.5, unless `BENCH_ANY_LOAD=1` is set; `results.json` records the load.

`scripts/compared` tries the rows of the README's comparison table on the same tools.
It prints each command that behaves another way, and exits 1 when there is one.
