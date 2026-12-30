class Ghi < Formula
  desc "Statically typed backend language with classes, compiling to Go"
  homepage "https://github.com/arm092/ghi"
  url "https://github.com/arm092/ghi/archive/refs/tags/v1.5.2.tar.gz"
  sha256 "3f6d1dc3db0aebf3b4aa6ff144de4c8613c10ecf6fe979baa4fcce96a26d58a7"
  license "MIT"

  depends_on "go"

  def install
    system "go", "build", *std_go_args(ldflags: "-s -w -X main.version=v#{version}"), "./cmd/ghi"
    system "go", "build", *std_go_args(output: bin/"mojave", ldflags: "-s -w -X main.version=v1.0.0"), "github.com/arm092/mojave/cmd/mojave"
    pkgshare.install "LICENSE", "THIRD_PARTY_NOTICES"
  end

  test do
    assert_match "ghi v#{version}", shell_output("#{bin}/ghi version")
    assert_match "mojave v1.0.0", shell_output("#{bin}/mojave --version")
    assert_match "mojave", shell_output("#{bin}/mojave help").downcase
    (testpath/"main.ghi").write <<~GHI
      namespace main
      import fmt "go:fmt"
      func main() {
        fmt.Println("hello from Homebrew")
      }
    GHI
    system bin/"ghi", "build", "-o", testpath/"hello", testpath
    assert_equal "hello from Homebrew\n", shell_output(testpath/"hello")
  end
end
