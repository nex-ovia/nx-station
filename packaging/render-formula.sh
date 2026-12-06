#!/usr/bin/env bash
# Render the Homebrew formula for nx-station to stdout.
# Usage: render-formula.sh <version> <sha256_arm64> <sha256_amd64>
set -euo pipefail

die() {
  echo "render-formula.sh: $*" >&2
  exit 1
}

if [[ $# -ne 3 ]]; then
  echo "usage: $0 <version> <sha256_arm64> <sha256_amd64>" >&2
  exit 2
fi

version="$1"
sha_arm="$2"
sha_amd="$3"

semver_re='^[0-9]+\.[0-9]+\.[0-9]+$'
sha_re='^[0-9a-fA-F]{64}$'

[[ $version =~ $semver_re ]] || die "version must be semver X.Y.Z, got '$version'"
[[ $sha_arm =~ $sha_re ]] || die "sha256 for arm64 must be 64 hex chars"
[[ $sha_amd =~ $sha_re ]] || die "sha256 for amd64 must be 64 hex chars"

cat <<FORMULA
class NxStation < Formula
  desc "Keep Claude Code Remote Control servers up per folder, startable from phone and web"
  homepage "https://github.com/nex-ovia/nx-station"
  version "${version}"
  license "Apache-2.0"

  depends_on :macos
  depends_on "tmux"

  on_macos do
    on_arm do
      url "https://github.com/nex-ovia/nx-station/releases/download/v#{version}/nx-station_#{version}_darwin_arm64.tar.gz"
      sha256 "${sha_arm}"
    end
    on_intel do
      url "https://github.com/nex-ovia/nx-station/releases/download/v#{version}/nx-station_#{version}_darwin_amd64.tar.gz"
      sha256 "${sha_amd}"
    end
  end

  def install
    bin.install "nx-station"
  end

  def caveats
    "Needs Claude Code logged in with a claude.ai account. Then run: nx-station setup"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/nx-station version")
  end
end
FORMULA
