#!/bin/sh
# Installs asq: downloads the release for this machine, checks it against the release's
# published checksums, and puts the binary in ~/.local/bin — the user's own directory,
# no sudo. What asq reads is the installing user's sessions, so a system-wide install
# is a place to name, not the default. Run again, it upgrades the asq on the PATH where
# it is — but for one Homebrew installed, which brew upgrade does.
#
#   curl -fsSL https://github.com/itswl/agent-session-query/releases/latest/download/install.sh | sh
#
#   VERSION=v1.2.0 sh install.sh                        a particular release instead of the latest
#   INSTALL_DIR=~/bin sh install.sh                     somewhere else than ~/.local/bin, or than
#                                                       where the asq on the PATH is
#   INSTALL_DIR=/usr/local/bin sh install.sh            the system-wide place, which needs sudo
#   ASQ_REPO=you/fork sh install.sh                     releases of a fork
#   ASQ_ALLOW_DOWNGRADE=1 sh install.sh                 reinstall the same version, or an older one
#   ASQ_SKIP_ATTESTATION=1 sh install.sh                skip the gh attestation check (warned)
set -eu

REPO="${ASQ_REPO:-itswl/agent-session-query}"

# An upgrade goes where the asq already installed is: a second one elsewhere would leave
# whichever comes first on the PATH running, and macOS keeps what a folder allowed asq
# for the binary at the path it was allowed for. A program of that name that is not asq
# is left alone.
current="$(command -v asq 2>/dev/null || true)"
was=""
case "$current" in
  /*) was="$("$current" --version 2>/dev/null | sed -n 's/^asq \([^ ]*\)$/\1/p' | head -n 1 || true)" ;;
esac
if [ -z "${INSTALL_DIR:-}" ] && [ -n "$was" ]; then
  # One Homebrew installed is Homebrew's to upgrade: its bin/asq is a link into the
  # Cellar, which a file written over it would take from Homebrew, and a service runs
  # Homebrew's opt path, which only brew upgrade moves on
  case "$current $(readlink "$current" 2>/dev/null || true)" in
    */Cellar/asq/*)
      echo "install.sh: the asq on your PATH, $current, is Homebrew's: brew upgrade asq upgrades it" >&2
      echo "  (INSTALL_DIR=~/bin sh install.sh installs another, elsewhere)" >&2
      exit 1 ;;
  esac
  INSTALL_DIR="$(dirname "$current")"
fi
INSTALL_DIR="${INSTALL_DIR:-$HOME/.local/bin}"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux)  os=linux ;;
  *) echo "install.sh: this script installs on macOS and Linux; on Windows use install.ps1" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64)  arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "install.sh: no release for $(uname -m) (there are amd64 and arm64)" >&2; exit 1 ;;
esac

version="${VERSION:-}"
if [ -z "$version" ]; then
  # The latest release redirects to its tag; the API is the fallback
  latest="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" 2>/dev/null || true)"
  version="${latest##*/}"
fi
if [ -z "$version" ] || [ "$version" = latest ]; then
  version="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1 || true)"
fi
if [ -z "$version" ]; then
  echo "install.sh: could not find the latest release; name one: VERSION=v1.2.0 sh install.sh" >&2
  exit 1
fi
# The version goes into a URL below: it must be a plain release tag, nothing with a
# slash, a dot-dot or a query in it.
if ! printf '%s' "$version" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$'; then
  echo "install.sh: VERSION must look like v1.2.0 (optionally -pre or +build), not: $version" >&2
  exit 1
fi
# Refuse to go backwards (or reinstall the same) over an asq already installed, unless
# asked: a downgrade undoes fixes, and an old archive name is an easy fat-finger.
if [ -n "$was" ] && [ -z "${ASQ_ALLOW_DOWNGRADE:-}" ]; then
  if printf '%s' "$was" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.-]+)?$'; then
    if awk -v a="$version" -v b="$was" 'BEGIN {
        split(substr(a,2), pa, "."); split(substr(b,2), pb, ".")
        for (i=1; i<=3; i++) {
          na = pa[i]+0; nb = pb[i]+0
          gsub(/[^0-9].*$/, "", pa[i]); gsub(/[^0-9].*$/, "", pb[i])
          if ((pa[i]+0) != (pb[i]+0)) exit ((pa[i]+0) < (pb[i]+0)) ? 0 : 1
        }
        sa = (index(a,"-") ? substr(a, index(a,"-")+1) : ""); sb = (index(b,"-") ? substr(b, index(b,"-")+1) : "")
        sub(/\+.*/, "", sa); sub(/\+.*/, "", sb)
        if (sa != sb) exit (sa == "" || (sb != "" && sa < sb)) ? 1 : 0
        exit 0 }'; then
      echo "install.sh: $version is not newer than the asq already installed ($was at $current): refusing" >&2
      echo "  name ASQ_ALLOW_DOWNGRADE=1 sh install.sh to install it anyway" >&2
      exit 1
    fi
  fi
fi

archive="asq-$os-$arch.tar.gz"
base="https://github.com/$REPO/releases/download/$version"
tmp="$(mktemp -d 2>/dev/null || mktemp -d -t asq)"
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "asq $version for $os/$arch"
if [ -n "$was" ] && [ "$current" = "$INSTALL_DIR/asq" ]; then
  echo "replacing asq $was at $current"
fi
if ! curl -fsSL "$base/$archive" -o "$tmp/$archive"; then
  echo "install.sh: release $version of $REPO has no $archive — name another with VERSION=…" >&2
  exit 1
fi

# What was downloaded is about to be run: it is checked first, and a release without
# checksums is not installed.
curl -fsSL "$base/SHA256SUMS" -o "$tmp/SHA256SUMS"
expected="$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/SHA256SUMS")"
if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$tmp/$archive" | awk '{print $1}')"
else
  actual="$(shasum -a 256 "$tmp/$archive" | awk '{print $1}')"
fi
if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
  echo "install.sh: checksum mismatch for $archive" >&2
  echo "  published ${expected:-(none)}" >&2
  echo "  got       $actual" >&2
  exit 1
fi

# A build attestation says who built the archive (the checksum above only says the
# download matches what this same origin published). When gh is there it must verify;
# when it is not, install goes on, warned — the checksum is same-origin only.
if [ -n "${ASQ_SKIP_ATTESTATION:-}" ]; then
  echo "install.sh: ASQ_SKIP_ATTESTATION is set: not verifying the build attestation" >&2
elif command -v gh >/dev/null 2>&1; then
  if ! gh attestation verify "$tmp/$archive" --repo "$REPO"; then
    echo "install.sh: gh attestation verify failed for $archive: refusing to install it" >&2
    exit 1
  fi
else
  echo "install.sh: warning: gh is not installed, so no build-attestation check; the checksum is same-origin only" >&2
fi

# Only the asq member is taken from the archive, and no member may point outside the
# directory it is unpacked into.
if ! tar -tzf "$tmp/$archive" | awk '/^\// || /(^|\/)\.\.\// { bad=1 } END { exit bad }'; then
  echo "install.sh: $archive holds a member with an absolute or parent path: refusing" >&2
  exit 1
fi
tar -xzf "$tmp/$archive" -C "$tmp" asq
chmod +x "$tmp/asq"

# The default directory is the user's own and always writable. One that was named and
# cannot be written — /usr/local/bin, say — takes sudo for the two commands that need it;
# with NO_SUDO it is an error, not a quiet install somewhere the reader did not name.
if mkdir -p "$INSTALL_DIR" 2>/dev/null && [ -w "$INSTALL_DIR" ]; then
  mv "$tmp/asq" "$INSTALL_DIR/asq"
elif [ -z "${NO_SUDO:-}" ] && command -v sudo >/dev/null 2>&1; then
  echo "installing to $INSTALL_DIR needs sudo"
  sudo mkdir -p "$INSTALL_DIR"
  sudo mv "$tmp/asq" "$INSTALL_DIR/asq"
else
  echo "install.sh: cannot write to $INSTALL_DIR — name a directory you can:" >&2
  echo "  INSTALL_DIR=~/bin sh install.sh" >&2
  exit 1
fi

echo "installed $INSTALL_DIR/asq"

# Say it when what was installed is not what a new shell will run. Debian and Ubuntu
# put ~/.local/bin on the PATH once the directory exists, so there a re-login is all
# it takes; elsewhere the line goes in the shell's file, named here.
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    case "${SHELL:-}" in
      *fish) echo "not on your PATH — add it once: fish_add_path $INSTALL_DIR" ;;
      *bash) echo "not on your PATH — add it:  echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> ~/.bashrc" ;;
      *)     echo "not on your PATH — add it:  echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> ~/.zshrc" ;;
    esac
    ;;
esac
if [ -n "$current" ] && [ "$current" != "$INSTALL_DIR/asq" ]; then
  echo "another asq is on your PATH at $current — remove it, or it stays the one that runs"
fi
if [ -n "$was" ] && [ "$current" = "$INSTALL_DIR/asq" ]; then
  echo "an asq serve kept running goes on as $was until it is restarted; asq doctor says which it runs"
fi
echo
echo "  asq ls          recent sessions"
echo "  asq serve       the page, at http://127.0.0.1:7717"
echo "  asq             everything else"
