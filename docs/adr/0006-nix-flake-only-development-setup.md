# A Nix flake is the only supported development setup

The repo needs Go, tflint (for the e2e tests), terraform (for the Supported Type list generator) and goreleaser. CI used to pin each tool on its own in each workflow. Contributors, and the agents working for the maintainer, had to find and install matching versions themselves. We decided that a Nix flake dev shell (`nix develop`, or direnv with `use flake`) is the only supported way to get these tools. Every Linux CI job runs through the same shell, so `flake.lock` is the single source of tool versions for local work, CI and agents. Agents get the tools by being started inside the shell.

Consequences:

- Windows contributors develop under WSL. Native Windows is still tested in CI: `windows-latest` can't run Nix, so it uses `setup-go` and `setup-tflint`, with the versions read from the flake by a required `tool versions` job, not pinned by hand.
- Dependabot's `nix` ecosystem updates only `flake.lock`, within the nixpkgs branch named in `flake.nix`. Moving to the next NixOS release, or to a newer Go attribute such as `go_1_27`, is a deliberate edit of `flake.nix`.
- The shell sets `GOTOOLCHAIN=local`, and `go.mod` has no `toolchain` directive, so Go never downloads a toolchain other than the flake's.
- `tflint-ruleset-pigeonhole` follows the same setup, minus terraform.
