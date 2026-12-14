class DbSlice < Formula
  desc "Cut a filtered, referentially consistent slice out of a database"
  homepage "https://matto.club/vetrina/db-slice"
  license "MIT"
  version "0.2.0"

  if OS.mac?
    if Hardware::CPU.intel?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.2.0/db-slice_0.2.0_darwin_amd64.tar.gz"
      sha256 "ab66cfcf5259658fcddf9168767ea925d0fd17685c1c1d49ffcb1d928f2c9376"
    elsif Hardware::CPU.arm?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.2.0/db-slice_0.2.0_darwin_arm64.tar.gz"
      sha256 "9921cb80a875b341ea5cf7800d27c9fae63dded6afe9c0380db3496579afb0aa"
    end
  elsif OS.linux?
    if Hardware::CPU.intel?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.2.0/db-slice_0.2.0_linux_amd64.tar.gz"
      sha256 "f3cf3bcc66f82a659b3d254055d7d4ebbf909e8d65007c9e2e5e343bc012fbb8"
    elsif Hardware::CPU.arm?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.2.0/db-slice_0.2.0_linux_arm64.tar.gz"
      sha256 "a9f11cf108a687e175e440f874eea719840293d9f74ef489e5fbbff1ff80e0eb"
    end
  end

  def install
    bin.install "db-slice"
  end

  test do
    output = shell_output("#{bin}/db-slice --help")
    assert_match "db-slice", output
  end
end
