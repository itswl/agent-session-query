# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.10"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.10/asq-darwin-arm64.tar.gz"
      sha256 "c51dbfc06a76b2b870229fc428641fb9ba4462ec79e72229e7b5fbc9b9aba9f4"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.10/asq-darwin-amd64.tar.gz"
      sha256 "67374f58f7d8289c635b50072bdaf2eb2968bb67b01de4bb1ca53da6dce3cf1b"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.10/asq-linux-arm64.tar.gz"
      sha256 "f4cd073ab18510dbd4c83f13caa9c5092c2d5d704864acd92d57211f9fbf4b00"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.10/asq-linux-amd64.tar.gz"
      sha256 "f5640101633bcfe06585660e443c9d1772149bab605fdbb9fd6b0a098bdfc468"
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
