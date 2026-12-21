# Benchmarks

[Back to the README](../README.md#performance)

## Go benchmarks

Run the Go benchmark from the repository root:

```sh
go test ./src/check -run '^$' -bench BenchmarkWorkspace -benchmem -cpu=2
```

`BenchmarkWorkspace` loads the config and answers, compares a template and project of 10 or 100 files, and computes coverage, all in one process.
`scripts/bench` instead times `parity check` on real projects, each run a fresh process.
