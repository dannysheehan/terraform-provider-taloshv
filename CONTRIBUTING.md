# Contributing

Use Go 1.27.5. Run these checks before opening a pull request.

```zsh
go mod verify
go mod tidy -diff
gofmt -l main.go internal
go vet ./...
go test -race ./...
go build -mod=readonly -o bin/terraform-provider-taloshv .
```

Use synthetic fixtures. CI runs without a Talos cluster or credentials.
Test changes to query failures and empty results separately. Keep diagnostics
free of server messages. Discuss proposed resource ownership and lifecycle
changes before implementing write operations.

Branches merge through pull requests after Provider checks pass.
