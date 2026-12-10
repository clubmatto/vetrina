class Fakedata < Formula
  desc "CLI tool to generate fake data rows for testing and development"
  homepage "https://matto.club/vetrina/fakedata"
  license "MIT"
  version "0.1.3"

  if OS.mac?
    if Hardware::CPU.intel?
      url "https://github.com/clubmatto/vetrina/releases/download/fakedata/v0.1.3/fakedata_0.1.3_darwin_amd64.tar.gz"
      sha256 "2d79043a6b36885ca5a3d665fbdcb53d9c95549fe5e8c17f72f910e5cee1eacf"
    elsif Hardware::CPU.arm?
      url "https://github.com/clubmatto/vetrina/releases/download/fakedata/v0.1.3/fakedata_0.1.3_darwin_arm64.tar.gz"
      sha256 "2b90d9a7f537a9312041833bdca66831cdbe68f3e9fc5884df79b426865b00eb"
    end
  elsif OS.linux?
    if Hardware::CPU.intel?
      url "https://github.com/clubmatto/vetrina/releases/download/fakedata/v0.1.3/fakedata_0.1.3_linux_amd64.tar.gz"
      sha256 "da47bb7a7dce1d1d3d9c1fb859ee4b05aa439ad354a21c2cdf612e2023c8edf6"
    elsif Hardware::CPU.arm?
      url "https://github.com/clubmatto/vetrina/releases/download/fakedata/v0.1.3/fakedata_0.1.3_linux_arm64.tar.gz"
      sha256 "85814ad670694831b2a19a7fa27df12931e48388fa6fd420f99afe245cb5eac2"
    end
  end

  def install
    bin.install "fakedata"
  end

  test do
    output = shell_output("#{bin}/fakedata --help")
    assert_match "fakedata", output
  end
end
