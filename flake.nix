{
  description = "tflint-ruleset-metadata development shell";

  # The NixOS stable branch. Dependabot updates flake.lock within this branch only:
  # moving to the next release is a deliberate edit here (docs/adr/0006-nix-flake-only-development-setup.md).
  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f (import nixpkgs {
        inherit system;
        # Terraform is unfree in nixpkgs.
        config.allowUnfreePredicate = pkg: nixpkgs.lib.getName pkg == "terraform";
      }));
    in
    {
      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShellNoCC {
          packages = [
            pkgs.go_1_26
            pkgs.tflint # e2e tests
            pkgs.terraform # Supported Type list generator (go generate ./schemas)
            pkgs.goreleaser
            pkgs.unzip # scripts/check-dist.sh
          ];
          # The shell has no C compiler.
          CGO_ENABLED = "0";
          # Always the flake's Go: never download another toolchain.
          GOTOOLCHAIN = "local";
        };
      });
    };
}
