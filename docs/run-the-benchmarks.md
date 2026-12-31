# Run the benchmarks

[Start here](start.md)

## Time parity's own work

```sh
go test ./src/check -run '^$' -bench BenchmarkWorkspace -benchmem -cpu=2
```

This reads the settings and answers, compares projects of 10 and 100 files, and works out the coverage, all in one process.

## Time your own projects

```sh
scripts/bench ~/work/app ~/work/shop
```

This times `parity check` in each, with a fresh start every time, and prints the middle run's time and memory.

## Compare with GNU diff and Copier

```sh
BENCH_RUNS=20 scripts/bench-compare
```

This times the newest release, writes the numbers to `charts.json`, and has [stave](https://github.com/whaaaley/stave) draw `assets/results-time.svg` and `assets/results-memory.svg` from them.

It needs `diff`, `copier`, `git`, [hyperfine](https://github.com/sharkdp/hyperfine) and GNU time, which macOS names `gtime`.

It won't start while the computer is busy, with a load above 1.5. Set `BENCH_ANY_LOAD=1` to run it anyway.

## What the comparison measures

The template has 1,000 files, and the project differs in 10. Each tool must first name those 10 and no others, or the benchmark stops.

- hyperfine reads the time, and GNU time the peak memory of the largest process, over as many runs. The first three don't count.
- On Linux, 2 MiB huge pages are off for every tool while memory is read. One more or less would move a peak by 2 MiB.

## Check the comparison table

```sh
scripts/compared
```

This tries the rows of the table in the README. It prints each command that behaves another way, and exits 1 when there is one.
