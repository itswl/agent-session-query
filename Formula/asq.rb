# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.15"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.15/asq-darwin-arm64.tar.gz"
      sha256 "b3d1593d37a68deb74d5e62ad48c0c407f7ebec553d823eb6eb489928cee9053"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.15/asq-darwin-amd64.tar.gz"
      sha256 "70d02dbe45c0a5ce401d8d19032e2b2251af4f6a9a24b96eb54c1a9b1fd379f2"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.15/asq-linux-arm64.tar.gz"
      sha256 "32f037ecc9cbe07226cb10ec2cbf70bd4dc438db9e036c0cca8a82c1f13a05c7"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.15/asq-linux-amd64.tar.gz"
      sha256 "72db26acb6c8f32d2cc89849a8f5f8eaf9483527c0a7f8b370fea16a2fb78508"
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
