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

## Security checks

Pull requests run dependency review for newly introduced advisories of
moderate severity or higher. The security job runs on pull requests,
main pushes and weekly. It scans reachable commit history with Gitleaks
and checks GitHub workflows with actionlint. GitHub CodeQL runs separately.

Renovate proposes routine dependency changes on Mondays before 06:00
in Brisbane. It requires a release timestamp and seven days of age,
groups minor and patch changes, and leaves merging to a maintainer.
Dependabot handles vulnerability alerts and security-only updates
independently of this routine schedule. Keep actions pinned to full commit
SHAs and verify checksums when updating standalone downloads.

Run `golangci-lint run ./...` and `terraform fmt -check -recursive examples`
locally. Scan the built executable with
`govulncheck -mode=binary bin/terraform-provider-taloshv`. Binary analysis
checks the linked build. Test additional platforms separately.

See [GitHub prereleases](docs/releases.md) for packaging, signing and verification.

For opt-in hardware checks see the [live acceptance procedure](docs/acceptance.md).
