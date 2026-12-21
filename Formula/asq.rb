# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.23"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.23/asq-darwin-arm64.tar.gz"
      sha256 "8a0a7b83e9c4e047c9b67c8cb6e59676759c7ba42cf74b7d7ae21ada6cb809c7"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.23/asq-darwin-amd64.tar.gz"
      sha256 "0001e79a6e916040e80ae5298a3ef951e2f6098763aeb134582b92b16bea1219"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.23/asq-linux-arm64.tar.gz"
      sha256 "4c57c4f6bd28f1934db78e6287b937360c64a46ed9dcfcab62b52bbc56a4c86c"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.23/asq-linux-amd64.tar.gz"
      sha256 "e28cd067db166eb1e9e4f81a52c66a913de83316ecf2ccfd06d64aea59e5afe5"
    end
  end

  def install
    bin.install "asq"
  end

  # What docs/deploy.md's LaunchAgent and unit do: started again after a failure only, and
  # Standard, not Background, which throttles it as work nobody is waiting for. It serves
  # on loopback with no settings: asq service install is the way to give it some.
  service do
    run [opt_bin/"asq", "serve"]
    keep_alive successful_exit: false
    process_type :standard
    error_log_path var/"log/asq.log"
  end

  test do
    assert_match "asq v#{version}", shell_output("#{bin}/asq --version")
  end
end
