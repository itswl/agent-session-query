# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.11"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.11/asq-darwin-arm64.tar.gz"
      sha256 "f9ef1516ceb183b6740b0b705e1b992c8a559391ebb8e4b0f4dd985d05c0aa44"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.11/asq-darwin-amd64.tar.gz"
      sha256 "e3824fdf08e5e0b41389b2c07c20385c6a8010557bf29b6255a3eccf62218645"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.11/asq-linux-arm64.tar.gz"
      sha256 "a010ea4bb3f55c3f23ef7b5deef596d4d8b42d4a3dd5b3b6242a3110dee75b8d"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.11/asq-linux-amd64.tar.gz"
      sha256 "8c88f79034cf4d057ba45fac75e1eab7fec374bc73c748fc88e67fab6399a4de"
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
