# Written by scripts/package_managers.py from the release's SHA256SUMS, for each release.
class Asq < Formula
  desc "Search, read and hand over the session history of every agent CLI"
  homepage "https://github.com/itswl/agent-session-query"
  version "1.6.16"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.16/asq-darwin-arm64.tar.gz"
      sha256 "512bb6556a7deb18f20a3b9976ae85cbfeb615c70b429bf63906a4287fda3493"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.16/asq-darwin-amd64.tar.gz"
      sha256 "3829ece32d3a8a2f17ac66b11da1cc3874c814933d50c969339a0dfd8e139066"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.16/asq-linux-arm64.tar.gz"
      sha256 "de1b9e615ef57a5dda4208fae90ac43af116dd84acc7b08918a2d536662ba6fc"
    end
    on_intel do
      url "https://github.com/itswl/agent-session-query/releases/download/v1.6.16/asq-linux-amd64.tar.gz"
      sha256 "61ba1f79fa9c037a28e69fb84a672e101a6cb3ad0e758a3fcef0b4bfa88f1fab"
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
