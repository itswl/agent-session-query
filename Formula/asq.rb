# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.22"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.22/asq-darwin-arm64.tar.gz"
      sha256 "43e370460fe000670864aa9a10b8da2f2334634688c40a791e12ea590d07a71c"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.22/asq-darwin-amd64.tar.gz"
      sha256 "7107d125356e8e81455edbbf119ad73cf12dc78813b9d58e134ccd4a10a5be18"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.22/asq-linux-arm64.tar.gz"
      sha256 "1cf81e5faff90b029be2d153cdfb8b43b3d72150908cccf98f980d81bf7d3f17"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.22/asq-linux-amd64.tar.gz"
      sha256 "1dd27a8c02dc35a41d83096576c5dcef6930b62eab2ccecc3fdf7559ddca4eea"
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
