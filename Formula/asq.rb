# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.14"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.14/asq-darwin-arm64.tar.gz"
      sha256 "e45ca9f8a2cbc157f7937979136f40bee9095709d57b7024566756fff0bddee7"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.14/asq-darwin-amd64.tar.gz"
      sha256 "cda48f986927954cc32b4b53d9a3d1f8797270a96f53d5055ac71f8e95956b38"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.14/asq-linux-arm64.tar.gz"
      sha256 "ddd34a490654470eddc82644ec6465e9d92a767d341a918d87738a452143c3c0"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.14/asq-linux-amd64.tar.gz"
      sha256 "82a8539f732d0e09d9b18f03db4d244b630fb0a57fe6541a5e670951f6c20f41"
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
