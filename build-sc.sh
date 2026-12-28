#!/bin/sh
set -eu
cd "$(dirname "$0")"
bins="$(cd "${1:?provide native bin directory}" && pwd)"
stage=$(mktemp -d)
mkdir -p "$stage/bin" dist
cp *.go go.mod go.sum licence.md index.html app.js presentation.js app.css arr-ui.css arr-ui.js "$stage/"
cp -R synology "$stage/"
out="$PWD/dist/PlayArrSC-0.1-0025-broadwellnk.spk"
cd "$stage"
python3 - <<'PY'
from pathlib import Path
import json
p=Path('synology/app/config')
cfg=json.loads(p.read_text())
app=cfg['.url'].pop('com.playarr.app')
app.update(title='PlayArr SC',port='18474')
cfg['.url']['com.playarr.sc']=app
p.write_text(json.dumps(cfg,indent=2)+'\n')
p=Path('synology/INFO')
values={'package':'PlayArrSC','displayname':'PlayArr SC','dsmappname':'com.playarr.sc'}
lines=[]
for line in p.read_text().splitlines():
 key=line.partition('=')[0]
 lines.append(f'{key}="{values[key]}"' if key in values else line)
p.write_text('\n'.join(lines)+'\n')
p=Path('synology/scripts/start-stop-status')
p.write_text(p.read_text().replace('PLAYARR_ADDR=127.0.0.1:8786','PLAYARR_ADDR=127.0.0.1:8787'))
p=Path('synology/conf/privilege')
d=json.loads(p.read_text())
d['username']=d['groupname']='sc-playarr'
p.write_text(json.dumps(d)+'\n')
for p in Path('synology/WIZARD_UIFILES').glob('*_uifile'):
 p.write_text(p.read_text().replace('Open PlayArr from','Open PlayArr SC from').replace('Existing libraries keep their settings.', 'This independent installation uses HTTPS port 18474 and its own database.'))
PY
go test -tags playarr_sc ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -tags playarr_sc -o bin/playarr .
for tool in yt-dlp deno svtplay-dl; do cp "$bins/$tool" bin/; done
python3 synology/build.py bin "$out"
echo "$out"
