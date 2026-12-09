{
  lib,
  buildGoModule,
  makeWrapper,
  atomicparsley,
  ffmpeg,
  yt-dlp,
  rev ? "dev",
}:

buildGoModule {
  pname = "mypod";
  version = rev;

  src = lib.fileset.toSource {
    root = ./..;
    fileset = lib.fileset.difference ./.. (
      lib.fileset.unions [
        ./.
        (./.. + "/.github")
        (./.. + "/example")
        (./.. + "/flake.nix")
        (lib.fileset.maybeMissing (./.. + "/flake.lock"))
      ]
    );
  };

  # Update with script/update-vendor-hash after changing go.mod / go.sum.
  vendorHash = "sha256-wRYHFr5eh7dUp6gwNNSm4GAEd4JkCpCqooSkf+qZ/5s=";

  # The Docker image is built static; so is this.
  env.CGO_ENABLED = "0";

  # The programs mypod runs to download and read episodes. A suffix, so a newer
  # yt-dlp already on PATH wins.
  nativeBuildInputs = [ makeWrapper ];
  postInstall = ''
    wrapProgram $out/bin/mypod --suffix PATH : ${
      lib.makeBinPath [
        atomicparsley
        ffmpeg
        yt-dlp
      ]
    }
  '';

  meta = {
    description = "Start your own podcast with just a folder of files";
    homepage = "https://github.com/parkr/mypod";
    license = lib.licenses.mit;
    mainProgram = "mypod";
  };
}
