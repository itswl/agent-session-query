# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.7"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.7/asq-darwin-arm64.tar.gz"
      sha256 "1d7caf39d2ecc360836eeabaed0e25058cf6e4124ea68b2ec6afd561faaac58b"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.7/asq-darwin-amd64.tar.gz"
      sha256 "cbb2a9654a451ead6db07dfab4a3751759404ab23d7806caf1975bb5ebcfc877"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.7/asq-linux-arm64.tar.gz"
      sha256 "5d6d51954b617eb27c1796c690e9158eec66f19bf90991b54f727ed3b3bfd47a"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.7/asq-linux-amd64.tar.gz"
      sha256 "f9ba700813ce6e8acc7da93a44b38b91cfd38b74172aff295449e3692931b2b1"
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
