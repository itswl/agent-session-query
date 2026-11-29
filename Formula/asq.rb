# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.8"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.8/asq-darwin-arm64.tar.gz"
      sha256 "066fad513303ef6fbfdf261da5ce51f87c3a895ffdfb802e0c9280f6df4a1a13"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.8/asq-darwin-amd64.tar.gz"
      sha256 "08bf0d9cee747d995ae7d38caedcf32f7d5e27a61e991a7c7a38dab71d682285"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.8/asq-linux-arm64.tar.gz"
      sha256 "e6b6a215fc3036bebe9b0167620136fab0b67d6312d50ba3bb6196e0e5a40eac"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.8/asq-linux-amd64.tar.gz"
      sha256 "522977ea2fc761dd27b9b6b81b20a48a499cb028348760bded3e3b768bacb815"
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
