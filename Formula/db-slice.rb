class DbSlice < Formula
  desc "Cut a filtered, referentially consistent slice out of a database"
  homepage "https://matto.club/vetrina/db-slice"
  license "MIT"
  version "0.1.0"

  if OS.mac?
    if Hardware::CPU.intel?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.1.0/db-slice_0.1.0_darwin_amd64.tar.gz"
      sha256 "90688abb65df83c597be0b567c5313264575c8e39ef16c15e071c083d2b836e9"
    elsif Hardware::CPU.arm?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.1.0/db-slice_0.1.0_darwin_arm64.tar.gz"
      sha256 "d8f31e51d21523f394e665bbf057e93e9eef3a94cdc39d0f90a1cbc933b73753"
    end
  elsif OS.linux?
    if Hardware::CPU.intel?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.1.0/db-slice_0.1.0_linux_amd64.tar.gz"
      sha256 "5f3e6d7029d33daddd168a3d55f5db23e06ada062efaec00f0bbf4848caaf199"
    elsif Hardware::CPU.arm?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.1.0/db-slice_0.1.0_linux_arm64.tar.gz"
      sha256 "6d80dd22c19c2804a7c9b387bc11d3a6a82bf0ad81cbd026138b099beacac348"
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
