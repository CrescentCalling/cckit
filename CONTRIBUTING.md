# Contributing

Thanks for helping. cckit is maintained for Crescent Calling projects, so changes that keep it small and predictable are the easiest to accept.

- Open an issue before a large change, so we can agree on the shape first.
- cckit uses the Go standard library only. Please don't add dependencies.
- Run `gofmt -w .` and `go test ./...` before opening a pull request.
- If you change the template under `internal/scaffold/template`, update the golden files with `go test ./internal/scaffold -run TestGolden -update` and review the diff.
- To try the full flow locally (needs Rokit): `go build -o /tmp/cckit . && /tmp/cckit init /tmp/game --name "Test Game" --yes`.
- Commit subjects start with an action verb ("Add", "Fix", "Update").
