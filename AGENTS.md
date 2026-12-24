# AGENTS.md

## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues (UncleSamSwiss/tflint-ruleset-metadata) via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default canonical labels: needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Tools

Go, tflint, terraform and goreleaser come from the Nix flake dev shell (`flake.nix`, ADR-0006), not from the system: start `claude` inside it (`nix develop`, or direnv). If a tool is missing, the session wasn't started in the shell; run the command as `nix develop -c <command>`.

## The `main` ruleset

The `main` ruleset (a repo setting, not a file) requires the `build.yml` check runs by job name: `tool versions`, `ubuntu-latest`, `windows-latest`, `release-snapshot`, `generated schemas`. Bot PRs auto-merge once these pass. Whenever you add, rename or remove a job or matrix entry in `build.yml`, update the ruleset's required checks to match, with `gh` (changes apply at once, so confirm with the user first):

```sh
id=$(gh api repos/{owner}/{repo}/rulesets --jq '.[] | select(.name == "main") | .id')
gh api repos/{owner}/{repo}/rulesets/$id --jq '{name, target, enforcement, conditions, bypass_actors, rules}' > ruleset.json
# edit .rules[].parameters.required_status_checks: {"context": "<job name>", "integration_id": 15368} (15368 = GitHub Actions)
gh api -X PUT repos/{owner}/{repo}/rulesets/$id --input ruleset.json
```
