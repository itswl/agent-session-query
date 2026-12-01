# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.13"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.13/asq-darwin-arm64.tar.gz"
      sha256 "11d35e112a362efb57e941217482d68a4b2b220ad1faa6e4eeef4f326455428d"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.13/asq-darwin-amd64.tar.gz"
      sha256 "6119d603fbfc5c771afdd053c995dba949ba1a5ebd0fddec3c5bc39f9b80cdbf"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.13/asq-linux-arm64.tar.gz"
      sha256 "5bc5078b6a43025cd9f7ad2ddec66e7a83c7d07652ab8d81f7d893c5d09151bd"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.13/asq-linux-amd64.tar.gz"
      sha256 "6cdafeac43033613f7f27e47aee4ab6674ee26a615302c4df62e76305d5a0c5c"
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
