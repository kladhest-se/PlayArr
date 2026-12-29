# PlayArr

PlayArr is a self-hosted library for TV shows, movies and online videos. Follow a series or creator to download new releases automatically, or save individual videos by link.

## Quick start with Docker Compose

1. Set `PLAYARR_PASSWORD` in a private `.env` file next to `compose.yaml`.
2. Give the container user (UID and GID 10001) write access to `config/` and `media/`.
3. Run `docker compose up -d --build` and open [PlayArr](http://127.0.0.1:8786).
4. Sign in as `admin`, choose your folders and add a show or channel.

Video conversion is optional. To pair [BrokkrMedia](https://github.com/kladhest-se/BrokkrMedia), open **Settings → Remote Transcoding**.

[Synology and setup](GUIDE.md) · [API](API.md) · [Changelog](CHANGELOG.md) · [GPLv3](licence.md)

## Build the Synology SPK

Fresh DSM installs offer a username (default `admin`), password and confirmation. Leaving both password fields blank gives anyone with network access full administrative access. Upgrades skip the account screen and keep your sign-in settings.

The standard package targets `broadwellnk` on DSM 7.4.1-90080 or newer. Install SynoCommunity **FFmpeg 8** (`ffmpeg8`) on the NAS. The standard service account is `sc-playarr`. For an older installation using `PlayArr`, read [DSM account selection](GUIDE.md#dsm-account-selection) before upgrading.

Use macOS or Linux with Git, Go 1.27.5, Python 3, curl, shasum, unzip, tar with xz support and Docker capable of running Linux AMD64 containers. Run the following in a fresh checkout. Skip the first two commands if already at the repository root.

```sh
git clone https://github.com/kladhest-se/PlayArr.git
cd PlayArr
set -e
mkdir -p dist/native
(cd dist/native && sh ../../synology/fetch-tools.sh)
sh synology/build-svt.sh dist/native/bin
```

The fetch script verifies yt-dlp, Deno and a standalone FFmpeg build. The SPK uses DSM’s FFmpeg package. Docker builds the Linux svtplay-dl executable. For subsequent builds you can reuse trusted Linux AMD64 executables named `yt-dlp`, `deno` and `svtplay-dl` in `dist/native/bin/` and start here.

```sh
set -e
go test ./...
for script in synology/scripts/*; do sh -n "$script"; done
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -ldflags="-s -w" -o dist/native/bin/playarr .
build=$(sed -n 's/^version=".*-\([0-9]*\)"$/\1/p' synology/INFO)
test -n "$build"
spk="PlayArr-0.1-$build-broadwellnk.spk"
python3 synology/build.py dist/native/bin "dist/$spk"
(cd dist && shasum -a 256 "$spk" > "$spk.sha256" && shasum -a 256 -c "$spk.sha256")
```

Find the unsigned SPK and checksum in `dist/`. Back up your configuration and database, then select the SPK in **DSM → Package Center → Manual Install**. For an upgrade, check that the version in `synology/INFO` is newer than the installed version. Renaming the file alone does not change the package version.

## Connections

In **Settings → Connections**, choose **Add connection → Plex → Sign in with Plex**. Approve access and select a server. Under Playback sync, optionally choose a library for each folder and a sync interval. Save and confirm to share playback history in both directions. Leave sync off for library refreshes only.

For optional conversions, open **Clients** in BrokkrMedia and choose **Add client**. Name the client, allow scanning and transcoding, and save. Copy the key into **Settings → Remote Transcoding → Add connection** with the HTTPS address, then select **Test and save**.

### Multiple BrokkrMedia workers

Add a connection for each server. Enter its HTTPS address and API key. Each server needs access to the same source files. Pause the conversion queue before editing an active pool. Open the conversion queue from Activity → Queue.

Set parallel jobs on each BrokkrMedia server. With one enabled server the app submits directly to its queue. With multiple servers, the app checks capacity and prioritizes available servers by priority (1 first, 100 last). Equal priorities favor more free slots, then fewer waiting jobs. If all are busy, a reachable server queues the request. The app retries waiting jobs on that server to keep their position. Running jobs stay on the original server. Disabling a server stops new submissions without cancelling running jobs.

### Services and media permissions

Open Settings → Services to manage enabled providers. Choose Add service to restore a removed provider. Disabling a service keeps its card and pauses queued downloads. Removing it also hides the card and retains its preferences. Manage the playback token inside TV4 Play. To delete the saved token, clear it using Remove saved credential before removing the service.

Settings → Connections lists saved integrations. Choose Add connection to configure a media server or notification endpoint.

In Media Management, enable Set permissions to set octal folder and file modes. For example, folder mode 775 gives files mode 664 when file mode is empty. Owner and group accept names or numeric IDs. Blank values preserve ownership. DSM can reject ownership changes by the package account. Check System → Logs for errors.

### Playback sync and worker storage

Open Settings → Connections and select the saved Plex or Jellyfin connection. Plex loads the available libraries from the saved server. Use Refresh libraries to retry. Library scans require permission on the server. Under Playback sync, use Find libraries, select a library and compare files before enabling sync.

In Settings → Remote Transcoding, enter the HTTPS address and client API key. For shared delivery enter the local share root, for example `/volume1/media_brokkrmedia`. Test and save retrieves the server hostname and UUID and verifies `<root>/<worker UUID>/finished/<client ID>`. Leave the path blank for HTTPS delivery. Original files must be mounted on the worker with aliases matching library directory names. Existing explicit media prefixes remain supported.

## YouTube pacing

YouTube transfers run one at a time and wait two minutes after each download attempt. Set the delay to 0–3600 seconds in Settings → Services → YouTube. Zero disables pacing. The timer is local to this process and resets on restart.

## Source quality

Best available and the built-in resolution limits select the highest available resolution within the profile, independently of automatic conversion. Unchanged factory H.264 profiles migrate on upgrade. To prioritize AVC even at lower resolution, set Preferred video codec to h264 under Settings → Quality.

## Conversion profiles

Update BrokkrMedia to support /v2/job first. Open Settings → Remote Transcoding → Conversion profiles. Each app keeps its own rules across workers. Apple ecosystem defaults to MP4 with HEVC (hvc1) and AAC-LC. Universal compatibility targets H.264. Storage efficient uses HEVC and rejects larger results. Custom lets you change quality, AAC bitrate, stream copying and larger-file acceptance.

Scan library checks compatibility without replacing files. Scan again after changing profiles to refresh decisions. Each new job keeps the profile it started with. Matching streams can be copied, including remuxing without encoding. The app skips detected HDR, 10/12-bit sources and extra tracks. Test one conversion before bulk conversion. Successful imports replace originals and the Apple preset allows larger output.

## Remote jobs in Activity → Queue

Enable automatic conversion in Settings → Remote Transcoding after testing the worker. New video downloads wait in a hidden file in the destination directory while the app checks them with local ffprobe (SynoCommunity FFmpeg 8). BrokkrMedia handles fallback inspection when local stream information is unavailable. The app imports the original when the profile skips conversion or installs the verified MP4 after conversion. If a staged job fails or is cancelled, use Retry or Import original. Scan & manage videos opens the library scan and conversion controls. Download pauses and conversion pauses remain independent.

### Automatic conversion rules

Open Settings → Quality → Video conversion rules. Manual leaves downloads alone. When reachable checks the enabled workers before submitting a matching job. A busy server can queue it. If none responds for that media root, the original is kept. Always queue retains the existing automatic workflow with retry for failures. Source codec, minimum height and video re-encoding filters apply to new automatic jobs only. Manual scans still evaluate the full output profile. Audio podcasts are excluded.
