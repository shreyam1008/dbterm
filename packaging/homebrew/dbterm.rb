class Dbterm < Formula
  desc "Keyboard-first database client with backup support"
  homepage "https://dbterm.shreyam1008.com.np/"
  url "https://github.com/shreyam1008/dbterm/archive/refs/tags/v0.14.0.tar.gz"
  sha256 "46cee4a7dd036fcce5cffb41b6ee1c826803d1355594970d54ced5da04358e27"
  license "MIT"
  head "https://github.com/shreyam1008/dbterm.git", branch: "main"

  depends_on "go" => :build

  def install
    system "go", "build",
      "-trimpath",
      "-buildvcs=false",
      "-ldflags", "-s -w -buildid= -X main.version=#{version}",
      "-o", bin/"dbterm",
      "./cmd/dbterm"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/dbterm --version 2>&1")
  end
end

# HOW TO PUBLISH THIS FORMULA:
#
# Option A — Personal Homebrew tap (fastest, no review required):
#   1. Create a GitHub repo named: homebrew-tap
#      (full name: github.com/shreyam1008/homebrew-tap)
#   2. Copy this file to: Formula/dbterm.rb inside that repo.
#   3. Users install with:
#        brew tap shreyam1008/tap
#        brew install shreyam1008/tap/dbterm
#
# Option B — Official Homebrew core (requires significant traction):
#   - Requires ~30 forks or evidence of real usage.
#   - Submit PR to https://github.com/Homebrew/homebrew-core
#   - Start with the tap first.
#
