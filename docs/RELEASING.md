# Releasing

A release is a GitHub release that `tflint --init` installs from. Pushing a `v*.*.*` tag runs `.github/workflows/release.yml`, which:

1. builds the plugin with GoReleaser (`.goreleaser.yml`, `CGO_ENABLED=0`, the Go toolchain from `go.mod`) into a **draft** release,
2. checks the layout with `scripts/check-dist.sh`: one `tflint-ruleset-metadata_<os>_<arch>.zip` per platform holding only the binary, and a `checksums.txt` listing every zip,
3. signs `checksums.txt` and the zips with a GitHub artifact attestation ([ADR-0004](adr/0004-release-signing-with-artifact-attestations.md)),
4. publishes the draft. Until then, `tflint --init` can't see the release, so nobody installs it unverified.

Tags with a pre-release suffix (`v0.1.0-rc.1`) become GitHub pre-releases.

## Steps

1. Make sure `main` (or the release branch) is green in CI. The `release-snapshot` job in `build.yml` already runs GoReleaser and the layout check on every push.
2. Optionally, check the layout locally:

   ```sh
   export GOTOOLCHAIN=$(sed -n 's/^toolchain //p' go.mod)
   goreleaser release --snapshot --clean && scripts/check-dist.sh
   ```

   Without `GOTOOLCHAIN`, GoReleaser builds with whatever Go is installed, and the check fails on the toolchain.
3. Update the fallback `version` in `main.go` to the version you release. The release build overrides it with the tag (`-X main.version`), so this only matters for `make build`.
4. Tag and push. Only maintainers do this:

   ```sh
   git tag v0.1.0-rc.1
   git push origin v0.1.0-rc.1
   ```

5. Watch the `release` workflow. If it fails before the last step, delete the draft release and the tag, fix the problem, and tag again.
6. Check that `tflint --init` installs and verifies the release, in an empty directory with this `.tflint.hcl`:

   ```hcl
   plugin "metadata" {
     enabled   = true
     source    = "github.com/UncleSamSwiss/tflint-ruleset-metadata"
     version   = "0.1.0-rc.1" # the tag without the "v"
     signature = "attestation"
   }
   ```

   ```sh
   GITHUB_TOKEN=$(gh auth token) tflint --init
   tflint --version
   ```

   `tflint --init` should log "Verifying using artifact attestations", and `tflint --version` should list `ruleset.metadata` with the released version. `GITHUB_TOKEN` avoids GitHub API rate limits. You can also check a download yourself with `gh attestation verify <file> --repo UncleSamSwiss/tflint-ruleset-metadata`.
