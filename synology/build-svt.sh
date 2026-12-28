#!/bin/sh
set -eu
docker run --rm --platform linux/amd64 --entrypoint /bin/bash python:3.11-slim-bullseye -ec '
apt-get update >&2 && apt-get install -y --no-install-recommends binutils >&2
pip install  svtplay-dl==4.223 pyinstaller >&2
cd /tmp
printf "%s\n" "import os, sys" "if os.environ.get(\"PLAYARR_SVT_ZIP\"): sys.path.insert(0, os.environ[\"PLAYARR_SVT_ZIP\"])" "from svtplay_dl import main" "sys.exit(main())" > cli.py
pyinstaller --onefile --collect-all svtplay_dl --collect-all certifi --name svtplay-dl cli.py >&2
dist/svtplay-dl --version >&2
cat dist/svtplay-dl' > "$1/svtplay-dl.tmp"
chmod 755 "$1/svtplay-dl.tmp"
mv "$1/svtplay-dl.tmp" "$1/svtplay-dl"
