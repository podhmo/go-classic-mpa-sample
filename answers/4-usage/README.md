# Store method usage CSV

From this directory, run:

```sh
go run . -root ../.. > ../4-usage.csv
```

`minigo` must be available on `PATH`; this script uses `minigo inspect refs --json` for every exported method found on `Store`. It queries the default source set and the `story` and `e2e` build tags, then deduplicates each reference by file and line. Interface references come from minigo's `via_interface` results. References in `_test.go` files are combined in the `test` column; the other columns count non-test direct and interface references.

The source inventory is parsed from `../../internal/store` and includes exported methods declared on `Store` or `*Store`. Nested modules are outside the scan; in particular, `cmd/storybook` is excluded as requested.
