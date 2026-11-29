# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.6"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.6/asq-darwin-arm64.tar.gz"
      sha256 "8d32cdc429d809d38f71122f83738bd01e5b5cd50b330952a28ceb4e28abc82f"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.6/asq-darwin-amd64.tar.gz"
      sha256 "8411d630e0f6a80035cc1db70bce577a344f30ada0dc0e694009c0e030bd9b09"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.6/asq-linux-arm64.tar.gz"
      sha256 "ea8c3dd2451901926c4793364c1a70dbf351579d19a8c10e10817e0ea64766b2"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.6/asq-linux-amd64.tar.gz"
      sha256 "1c97c9250176c57f7e3b5827c9053963ef97ea7721566ddd6b88c888a48add72"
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
