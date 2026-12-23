# Go browser tests

Install Chrome or Chromium, the Go version in `go.mod` and PostgreSQL 17. Give the test role CREATE on a separate database ending in `_test`. Follow the [quickstart](../../specs/001-automate-media-search/quickstart.md) to set `TEST_DATABASE_URL`.

From the repository root run

```sh
go generate ./internal/web
go test -race -count=1 ./tests/browser
```

The Go driver starts temporary browser profiles. Fixtures bind random loopback ports and use synthetic media. Set `SCREENSHOT_DIR` to an existing absolute directory to save the two History screenshots during `TestViews`.
