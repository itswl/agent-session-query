# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.21"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.21/asq-darwin-arm64.tar.gz"
      sha256 "09f229fd8d3f92a105471367719eca9c14d7b4754855049f72ddcef6ff32c2cf"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.21/asq-darwin-amd64.tar.gz"
      sha256 "94ef400148f01e90938989afb87d6dae06889a608d90bd4e0e4f6b5cf0c94e80"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.21/asq-linux-arm64.tar.gz"
      sha256 "b346197d7ed86564503420154eaa6d78d03da796f711c1e91ffb2702b636c56f"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.21/asq-linux-amd64.tar.gz"
      sha256 "47d514d039277f1f543396175c89491d9e32ebcd83235266bce9e59e6308c28f"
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
