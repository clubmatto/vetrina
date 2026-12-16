class DbSlice < Formula
  desc "Cut a filtered, referentially consistent slice out of a database"
  homepage "https://matto.club/vetrina/db-slice"
  license "MIT"
  version "0.2.1"

  if OS.mac?
    if Hardware::CPU.intel?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.2.1/db-slice_0.2.1_darwin_amd64.tar.gz"
      sha256 "c8c61f0845684693c36177b548bb04b2afb11efc568f3225df3436abe804e5e9"
    elsif Hardware::CPU.arm?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.2.1/db-slice_0.2.1_darwin_arm64.tar.gz"
      sha256 "572a08e509b7eebac07c94d82e76d84531d674a75fc20ff5d33ac9942f6cf60f"
    end
  elsif OS.linux?
    if Hardware::CPU.intel?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.2.1/db-slice_0.2.1_linux_amd64.tar.gz"
      sha256 "aac35b708b1726723fe413f9ec95b0fd038c27a44ad05cc2d18bc87d5595da1a"
    elsif Hardware::CPU.arm?
      url "https://github.com/clubmatto/vetrina/releases/download/db-slice/v0.2.1/db-slice_0.2.1_linux_arm64.tar.gz"
      sha256 "d838c1ae2762b1e77c30295f0ef86bda6a7b0fe73f0fa40adf764a0f08298065"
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
