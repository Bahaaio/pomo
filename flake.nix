{
  description = "A simple Pomodoro timer TUI application written in Go.";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs =
    { self, nixpkgs, ... }:
    let
      allSystems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];

      forAllSystems =
        f:
        nixpkgs.lib.genAttrs allSystems (
          system:
          f (import nixpkgs { inherit system; })
        );
    in
    {
      packages = forAllSystems (
        pkgs:
        {
          default = pkgs.buildGoModule {
            pname = "pomo";
            version = "1.2.1";

            src = pkgs.lib.fileset.toSource {
              root = ./.;
              fileset = pkgs.lib.fileset.unions [
                (pkgs.lib.fileset.fileFilter (file: file.hasExt "go") ./.)
                ./go.mod
                ./go.sum
                ./config/pomo.png
              ];
            };

            vendorHash = "sha256-iB9SpIFpbKc5njx3e16J+9jyPlvH6JxnNo2A+Oju5TA=";

            ldflags = [
              "-s"
              "-w"
            ];

            meta = with pkgs.lib; {
              description = "Customizable TUI Pomodoro timer with ASCII art, progress bar, desktop notifications, and productivity statistics";
              homepage = "https://github.com/Bahaaio/pomo";
              license = licenses.mit;
              platforms = platforms.linux ++ platforms.darwin;
              mainProgram = "pomo";
            };
          };
        }
      );

      # the package is exposed as a check, so `nix flake check` covers it
      checks = nixpkgs.lib.genAttrs allSystems (
        system:
        {
          default = self.packages.${system}.default;
        }
      );
    };
}
