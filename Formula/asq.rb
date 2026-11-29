# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.9"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.9/asq-darwin-arm64.tar.gz"
      sha256 "bdaed62f577deb49af7d3ffd055bc9b1b00154253f1b7aad709e7ef6a1e2cbd9"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.9/asq-darwin-amd64.tar.gz"
      sha256 "c76d986666eade34c7d8c328dc51bb1cf0fdb1059b76f78d84f7235364e70a50"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.9/asq-linux-arm64.tar.gz"
      sha256 "bd004c2692f045395771d3b7b3a7ecb0b34a2f1d42a19e852ec6313ba05d017d"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.9/asq-linux-amd64.tar.gz"
      sha256 "589e43df6835112d3d2c15e350859d2fede506a17a8e6736b7ae1b3f8bd5a21f"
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
