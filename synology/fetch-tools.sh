#!/bin/sh
mkdir -p bin
set -eu
url=https://github.com/yt-dlp/yt-dlp/releases/download/2026.12.12
curl -fsSL "$url/SHA2-256SUMS" -o sums
curl -fsSL "$url/yt-dlp_linux" -o yt-dlp_linux
grep ' yt-dlp_linux$' sums | shasum -a 256 -c -
cp yt-dlp_linux bin/yt-dlp
url=https://github.com/denoland/deno/releases/download/v2.9.10
f=deno-x86_64-unknown-linux-gnu.zip
curl -fsSL "$url/$f.sha256sum" -o sums
curl -fsSL "$url/$f" -o "$f"
shasum -a 256 -c sums
unzip -o "$f" -d bin
chmod +x bin/*
url=https://github.com/BtbN/FFmpeg-Builds/releases/download/latest
f=ffmpeg-master-latest-linux64-lgpl.tar.xz
curl -fsSL "$url/checksums.sha256" -o ff.sums
curl -fsSL "$url/$f" -o "$f"
grep "$f" ff.sums | shasum -a 256 -c -
tar -xf "$f"
cp ffmpeg-*/bin/ffmpeg ffmpeg-*/bin/ffprobe bin/
