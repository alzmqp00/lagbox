# For a tap of its own: it installs the released file instead of building from source.
class Lagbox < Formula
  desc "Says why a computer is slow, even after the slowdown is over"
  homepage "https://github.com/alzmqp00/lagbox"
  version "@VERSION@"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/alzmqp00/lagbox/releases/download/v@VERSION@/lagbox-darwin-arm64"
      sha256 "@SHA256_DARWIN_ARM64@"
    end
    on_intel do
      url "https://github.com/alzmqp00/lagbox/releases/download/v@VERSION@/lagbox-darwin-amd64"
      sha256 "@SHA256_DARWIN_AMD64@"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/alzmqp00/lagbox/releases/download/v@VERSION@/lagbox-linux-arm64"
      sha256 "@SHA256_LINUX_ARM64@"
    end
    on_intel do
      url "https://github.com/alzmqp00/lagbox/releases/download/v@VERSION@/lagbox-linux-amd64"
      sha256 "@SHA256_LINUX_AMD64@"
    end
  end

  def install
    bin.install Dir["lagbox-*"].first => "lagbox"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/lagbox -version")
  end
end
