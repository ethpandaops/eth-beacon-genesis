# eth-beacon-genesis

CLI tool for generating Ethereum beacon chain genesis states from execution-layer genesis data, validator definitions, and consensus presets.

## Repository Layout

- `beaconchain/`: Per-fork genesis state builders (`phase0` through current in-development forks)
- `beaconconfig/`: Consensus chain configuration and preset loading
- `beaconutils/`: Shared genesis helpers, including `GetDynSSZ(cfg)`
- `eth1/`: Execution-layer genesis block loading and Eth1 data extraction
- `validators/`: Validator deposit, mnemonic, and withdrawal credential generation
- `cmd/`: CLI entry points (`eth-beacon-genesis`)

## Build & CI Checks

Run these checks locally before opening or updating a PR (they match `.github/workflows/_shared-check.yaml` and `Makefile`):

```bash
gofmt -s -w .
go vet ./...
staticcheck ./...
golangci-lint run
make test
```

## SSZ & Merkleization Rules

- Always use `github.com/pk910/dynamic-ssz` via `beaconutils.GetDynSSZ(cfg).HashTreeRoot(...)` (with `sszutils.Annotate` or SSZ struct tags for dynamic sizing and limits) instead of hand-rolling `sszutils.HashWalker` or `HashWithFastSSZHasher` loops.
- Keep SSZ encoding and root calculation driven by the active chain spec (`cfg.GetSpecs()`) so mainnet, minimal, and custom devnet presets work without hardcoded limits.

## Fork & PR Hygiene

- Scope fork PRs strictly to the target fork files and wiring. Avoid editing unrelated historical fork builders unless required by a shared interface change.
- Avoid unnecessary `[]T{}` empty-slice initializers where `nil` is SSZ-identical. JSON empty-array normalization belongs in `go-eth2-client` marshalers, not in genesis state construction.
- Split mechanical cleanups, formatting sweeps, and unrelated refactors into separate PRs so fork diffs stay easy to review.
