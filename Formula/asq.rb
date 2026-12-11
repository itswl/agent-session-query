# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.20"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.20/asq-darwin-arm64.tar.gz"
      sha256 "751928ec2f0ea37f544704b0f0240c18ce8c51fc85899c6b0677289b2f90ccf8"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.20/asq-darwin-amd64.tar.gz"
      sha256 "94b9a7388e47bdca1fc1b9db6cef7b3e27f7e0497bae57419e5afde8647b9ca8"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.20/asq-linux-arm64.tar.gz"
      sha256 "febe7beb168b3b8d2b621d7b57ae7b6692d998959cc48a5062a829c9842ec87c"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.20/asq-linux-amd64.tar.gz"
      sha256 "1b2949a110c957452f30d0d925a689e98cf5bb7ed891b8ce585947b32e15e1ce"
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
