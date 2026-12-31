# Optional expression for an already trusted and pinned package set.
# No channel lookup, flake input, automatic download or target-tree inclusion.
{ pkgs }:
pkgs.buildGoModule {
  pname = "veilscope-local";
  version = "0.1.0-dev";
  src = pkgs.lib.cleanSource ./.;
  vendorHash = null;
  subPackages = [ "cmd/veilscope" ];
  env = {
    CGO_ENABLED = "0";
    GOWORK = "off";
    GOTOOLCHAIN = "local";
  };
  ldflags = [ "-s" "-w" "-buildid=" ];
  preBuild = ''
    export GOPROXY=off GOSUMDB=off
    go run -buildvcs=false ./cmd/ucdgen > "$TMPDIR/pinned.go"
    echo "5123c803ff37e82dd9aac735ae7244ad146bea295828de214aedd7b5f67a24b0  $TMPDIR/pinned.go" | sha256sum -c -
    cp "$TMPDIR/pinned.go" internal/ucd/tables_gen.go
  '';
  doCheck = true;
  checkPhase = ''
    runHook preCheck
    export GOPROXY=off GOSUMDB=off
    go test -buildvcs=false -count=1 ./...
    runHook postCheck
  '';
  postInstall = ''
    install -Dm644 ucd/LICENSE.txt "$out/share/licenses/veilscope/UNICODE-LICENSE.txt"
    install -Dm644 packaging/GO-LICENSE.txt "$out/share/licenses/veilscope/GO-LICENSE.txt"
  '';
  meta = {
    description = "Static Unicode source review prototype";
    mainProgram = "veilscope";
    platforms = [ "x86_64-linux" "aarch64-linux" ];
  };
}
