# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.12"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.12/asq-darwin-arm64.tar.gz"
      sha256 "35f179f4cc1104a48a23ab155a6d6e6accabc1f94ad126077f6e4de1b1ac702f"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.12/asq-darwin-amd64.tar.gz"
      sha256 "59d67726f82d37009f97956cb8b83b2582c7430aae0557869f4d5e6faa8f1eaa"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.12/asq-linux-arm64.tar.gz"
      sha256 "d54f47a806d90a247aafaa5d4a7a5c344ad5f41e09b2f0f3b1c685d46b16c33f"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.12/asq-linux-amd64.tar.gz"
      sha256 "a7905105f4779071afa76a6b5c6fbbde6687b4996daaca9054f9ba0822c375e6"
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
