# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.19"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.19/asq-darwin-arm64.tar.gz"
      sha256 "4b5f5aa1959343c3ee75b5d8924d748039089b61abaa13cdbfa19145ba2119fe"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.19/asq-darwin-amd64.tar.gz"
      sha256 "bc0bd6cec5862dbef5a748c032fdff38d86d3f468982cbae7ad8dd7902e523b6"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.19/asq-linux-arm64.tar.gz"
      sha256 "e37a7080e4b8f966941b98fcd9ba5fea3f22e1b5236d632c6dbc0d55f4b53edd"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.19/asq-linux-amd64.tar.gz"
      sha256 "5370edbef174316441a9dc095f14696fb208b9fadbe6012afdc79a6d0c2bf3ef"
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
