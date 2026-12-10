# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.18"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.18/asq-darwin-arm64.tar.gz"
      sha256 "b346ff7d7f2fc4f13bae92ee4a60a4b5994a8b5f5beee63ed4e27d69378f09d6"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.18/asq-darwin-amd64.tar.gz"
      sha256 "5409034309fe6892467151390d57e546b25a892dd90110e76073c15384c62c25"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.18/asq-linux-arm64.tar.gz"
      sha256 "15025c5bd6857e336e8f1141fcda9c9eac091ece710e32e6ba37f2c15204771c"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.18/asq-linux-amd64.tar.gz"
      sha256 "abaf9398e30851bd40cc627034f007f484332e168651966f4b66e9dc1156f7f1"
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
