# Releases are signed with GitHub artifact attestations, not PGP

`tflint --init` checks the signature of a plugin release's `checksums.txt` before trusting the checksums of the zip it downloads. TFLint (0.66) supports two ways: a GitHub artifact attestation of `checksums.txt`, or a detached PGP signature (`checksums.txt.sig`) checked against a `signing_key` that each user must paste into their `.tflint.hcl`.

We use artifact attestations. The release workflow runs `actions/attest` on `dist/checksums.txt` (and the zips). TFLint looks the attestation up by the file's digest and checks that it was issued by `https://token.actions.githubusercontent.com` to a workflow in `github.com/UncleSamSwiss/tflint-ruleset-metadata`. Users need no key, and we have no private key or passphrase secret to keep, rotate or leak.

Consequences:

- Verification only works while the repository is public: TFLint ignores attestations on private repositories, and it doesn't support them on GitHub Enterprise Server.
- With the default `signature = "auto"`, a release that has neither an attestation nor a PGP signature is installed **without** verification. So the workflow creates the release as a draft and publishes it only after the attestation exists, and the README tells users to set `signature = "attestation"` to make verification mandatory.
- If we ever need PGP (for example for a TFLint version older than attestation support), it can be added next to the attestation without breaking anyone: `auto` prefers the attestation.
