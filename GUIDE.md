# PlayArr 0.1 setup and reference

A self-hosted library for YouTube creators, SVT Play and TV4 Play, with direct link support for NRK TV, DRTV, Yle Areena, Twitch and experimental Vimeo support. Search a provider in Add new or use Custom Download to queue an individual video without subscribing.

## Synology Container Manager

Use the AMD64 build on the DS3622xs+. The default service port is 8786. Run only one instance per data directory. Keep both config and media on writable local storage, separate from one another. Allow enough space in the selected temporary directory for the largest video and its streams.

1. Copy the Docker archive from dist and compose.synology.yaml to a private project folder on the NAS. Import the image into Container Manager or use the commands below.
2. Create config and media folders in that directory. Grant read/write access to the chosen UID/GID. Use a dedicated account. Place a private .env file beside the compose file with PLAYARR_UID, PLAYARR_GID and a randomly generated PLAYARR_PASSWORD, one assignment per line.
3. Start the project in Container Manager or from that directory with Docker Compose.

```sh
docker load -i PlayArr-0.1-0001-docker-amd64.tar.gz
docker compose -f compose.synology.yaml up -d
```

Open the service through an HTTPS reverse proxy targeting 127.0.0.1 port 8786 on the NAS, or forward the port from a trusted machine with `ssh -L 8786:127.0.0.1:8786 user@nas` and open http://127.0.0.1:8786. Use **admin** and the configured password. The service uses HTTP Basic authentication and has no built-in TLS. Keep it private. Avoid exposing the HTTP port to a network.

## Native DSM alpha

Target DSM 7.4.1-90080 Update 2, DS3622xs+, broadwellnk. The unsigned SPK is experimental. Run `sh check-nas.sh` first. The native tools require glibc 2.28 or later. Package Center acceptance, permissions and tool compatibility still need verification on a NAS. Test on a separate system with disposable media first.

Use Package Center → Manual Install with the 0.1 SPK. Back up package data first. DSM may reject an in-place downgrade from higher builds such as 0.1.0-0012 or refuse a same-version reinstall. Do not uninstall to force a downgrade. Wait for active transfers before upgrading. DSM controls which fields appear for a manually installed package. The version and build date are in the description. There is no online update feed.

On a fresh DSM install, leave both password fields blank to disable sign-in. Anyone who can reach PlayArr then has full administrator access, including the automation key. Use this only on a trusted network. To enable sign-in, enter a username and a unique password during installation. Passwords entered in the installer are stored as salted PBKDF2 hashes. Open Settings → Media Management to change the defaults. Use Browse to navigate readable shares and subfolders, then select Use this folder. You can append a new folder name before saving. Docker browsing starts at the configured media mount. The native package requests read/write permission for the PlayArr package account on the download-playarr share on each start, using DSM's data-share resource. DSM can create that share if missing. The share remains after uninstall. On upgrades verify permissions in DSM if access is denied. Other shares require explicit grants. Docker continues to use mount permissions.

Upgrades skip the account screen and preserve existing credentials and sign-in preferences. Existing storage settings and channel locations remain unchanged. The uninstall screen explains which data to back up.

Launch PlayArr from the DSM main menu as an administrator. New installations use HTTPS port 18473. Upgrades retain the saved port. Allow the chosen TCP port for trusted clients in DSM Firewall manually. The package omits fixed port registration so Package Center may omit its URL. Open the launcher or substitute your port in https://NAS-HOST:18473/playarr on a private network. The package generates a self-signed certificate. Verify its SHA-256 fingerprint on the NAS before trusting it with your password.

```sh
sudo openssl x509 -in /var/packages/PlayArr/var/playarr-tls.pem -noout -fingerprint -sha256
```

If enabled, sign in with the installer credentials. Only legacy installations that kept their generated login use **admin** and the password in /var/packages/PlayArr/var/password. Keep the password and private key confidential. The original loopback HTTP listener on 8786 still works with a reverse proxy or SSH tunnel. Do not expose the selected port to the internet. Restrict it to trusted clients in the DSM firewall. To renew an expired certificate, stop the package, move the PEM to a secure backup and restart.

## First launch and storage

The two-step web wizard opens after sign-in if storage has not been configured. Docker continues to use this wizard. Queued work waits until setup is complete. At each package start DSM creates or reuses the download-playarr share. New libraries use /volume1/download-playarr (or the actual DSM volume) with subdirectories `incomplete`, `tv-shows`, `movies` and `content creators`. Existing configurations keep their paths. If setup fails, check permissions and choose paths in the wizard. In DSM Control Panel → Shared Folder → Edit → Permissions → System internal user, grant PlayArr read/write access to the chosen shares. In Docker use mounted container paths such as /media/playarr.

Choose a default destination and a separate temporary directory. Missing subfolders are created when saving. The destination must support hard links. Settings → Media Management reopens setup. Changes apply to new channels and future temporary jobs. Existing channel folders and files stay in place.

## Workflow

In Settings → Media Management, set one root each for TV Shows, Movies and Content Creators. Choose Edit naming beside a root to configure both folder and file names. Daily and Documentary formats are in TV Shows. Leave either blank to inherit the standard episode filename. Apply your edits and save changes before importing. Existing titles keep their paths.

Choose Import on a saved root. TV and movie folders are matched automatically against both Play catalogues. Use Show all folders to edit an unmatched title. Select the correct result, check the folder and choose Import selected. Import leaves files in place and monitoring off. Review the downloaded count before starting downloads. Files with other names may remain unrecognized.

Use Refresh & scan for existing shows. Episode details depend on provider coverage. PlayArr sends TV show titles to [TVmaze](https://www.tvmaze.com/) for episode guide data ([CC BY-SA](https://creativecommons.org/licenses/by-sa/4.0/)). Missing dates stay blank.

Settings → Sources controls SVT Play, TV4 Play and YouTube independently. Each source has its own queue with one active download by default. Set Parallel downloads to 1–4 per source. Limits apply to the actual video provider, including cross-service episodes. Lowering a limit or disabling a source lets active transfers finish. Queue groups active and waiting files by provider. Interactive search controls Add New and import searches. Automatic downloads can be limited by matching tags and known publication age. Priority 1 runs first among otherwise equal jobs. A refresh interval of 0 disables the scheduled source refresh. Metadata and disk scans have separate schedules. The connection test checks website reachability only.

Movie previews and metadata refreshes send the title to IMDb suggestions. PlayArr looks for a unique movie with a matching title and corroborating year or cast member. Enter the IMDb ID and year manually if needed. The optional OMDb key in Sources enables rating and credit lookups by IMDb ID. New movie paths use names such as `Home.Alone.1990.tt0099785/Home.Alone.1990.WEB-DL-1080p.tt0099785-svtplay.mkv`. Unknown fields are omitted. For an existing movie, refresh metadata, use Edit → Use movie folder format, then review the video and subtitle changes in Rename Preview. Upgrades keep the existing path until renamed.

Discover searches shows, movies and creators together. Browse daily picks, filter by source or media type, or paste a link. The last five text searches stay in this browser until cleared.

Add New follows the active library. Movies and TV Shows search SVT Play and TV4 Play together. Only Movies offers Include YouTube for individual videos. Content Creators accepts a YouTube channel URL, @handle, or public video link to find its channel. Paste an SVT Play or TV4 Play programme URL into TV Shows or Movies to preview it directly. From All, choose the library first. Paste a channel link or handle for a precise match. Swedish search matches title slugs in public sitemaps cached for one hour. Select a result to preview it. SVT single titles use the selected library and may include standalone programmes. TV4 metadata determines the category for programme links. Choose the destination category for direct episode links.

Custom Download accepts one HTTPS video link and queues it immediately. This creates a separate Single folder with a stable identifier under the applicable destination. Check Custom Download or Activity for status.

Settings → Services → TV4 Play accepts an optional TV4 Play playback token without the Bearer prefix. The service stores it in the private connections file. Keep that file confidential. Replace expired tokens manually. TV4 playback is experimental and requires account access. Known DRM episodes are listed without a download action. Live, protected and geographically restricted material may be unavailable.

Choose one folder name for a library item. Each scan recognizes nonempty MP4, MKV, MOV and WebM files ending in a bracketed provider ID before the extension. Library Import also scans one subfolder level and recognizes unique S01E02 numbers and a single video in a matched single-film folder. Deleting a channel removes its database entry and keeps media files.

Adding a channel never schedules the initial catalogue. Adding, importing or manually refreshing a YouTube channel requests its full public Videos tab. For existing channels use Refresh & scan to list older uploads. Future monitoring leaves backfilled videos available for manual download. Previews and scheduled checks read the latest 50 uploads. Only enable monitoring where you have permission to download. Live and scheduled streams are skipped. Workers show yt-dlp progress per stream and mark completion after the file is written. Interrupted jobs restart from scratch. Existing files are never overwritten. Artwork loads directly from provider image servers in the browser.

The DSM package requires SynoCommunity FFmpeg 8 (ffmpeg8). Package Center manages FFmpeg and ffprobe. On first start, PlayArr downloads yt-dlp, Deno and svtplay-dl into persistent package data. SVT uses a private Python environment installed via a checksum-verified uv executable. Allow GitHub and PyPI access. Failed installations retry automatically and affected jobs stay queued. Check System status or service.log for progress. DSM checks for and installs newer stable downloaders on startup and hourly. System → Updates lists paths, versions and manual controls. GitHub and PyPI release digests and version probes are checked before replacement. SVT updates reuse the private Python runtime, so dependency changes may require a new SPK. SVT supports resolution limits, container and subtitle mode. yt-dlp-specific format preferences and rate limits do not apply to svtplay-dl.

## Recovering from storage failures

If SQLite cannot save the library, PlayArr shows a warning and pauses new download starts. Existing transfers can finish. Changes remain in memory while PlayArr retries every ten seconds. Check free space and write permissions on the config directory. Wait for the warning to clear before restarting, as restarting discards unsaved changes.

Recycle Bin → Forget missing file removes a stale record only when the file is absent. Confirm the share is mounted first. PlayArr clears expired missing entries automatically when it can open their containing folder. Restore works for locally saved videos even when the provider now allows streaming only.

## Development

Use Go 1.27.5, svtplay-dl, yt-dlp with EJS, Deno, FFmpeg and ffprobe on PATH. Set PLAYARR_PASSWORD and run `go test ./...` then `go run .`. For a source container build use compose.yaml and `docker compose up --build` with the same folder and password setup.

The binary embeds index.html, app.css, app.js and presentation.js. Rebuild after changing them. The browser requests a full snapshot on first load, then polls for queue changes using the library version. Clients requesting /api/library without a query still receive the original array.

Run `sh build-sc.sh dist/native/bin` after preparing the native tools to build the separate PlayArr SC package. The playarr_sc build tag selects the SC ports, launcher, cookie and share path. The script stages the matching DSM configuration for its tests.

For the private standalone artifacts, run these commands from the repository root in a fresh build directory under dist. The fetch script downloads verified yt-dlp and Deno releases and a rolling FFmpeg LGPL build. Review third-party redistribution requirements before sharing artifacts.

```sh
mkdir -p dist/native
(cd dist/native && sh ../../synology/fetch-tools.sh)
sh synology/build-svt.sh dist/native/bin
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/native/bin/playarr .
python3 synology/build.py dist/native/bin dist/PlayArr-0.1-0001-broadwellnk.spk
docker build --platform linux/amd64 -t playarr:0.1-0001-amd64 -f synology/Dockerfile dist/native
docker save playarr:0.1-0001-amd64 | gzip > dist/PlayArr-0.1-0001-docker-amd64.tar.gz
```

## Release policy

Keep PlayArr at 0.1 until the owner explicitly requests a version change. Keep the build number fixed at 0001 for every rebuild until explicitly requested otherwise.

## Access & API

Passwords require no specific combination of characters. DSM accepts 1–256 characters. Use a unique password. With a password configured, under **Access & API**, clear **Require sign-in** and confirm to open library management to anyone who can reach the server. Keep this on for shared or exposed networks. Access settings, connection settings and storage writes still require the administrator password. Use a private browser window to verify login behavior because browsers may remember HTTP credentials.

The [automation API](API.md) always requires an X-Api-Key. The server generates one on first start. Protect the configuration directory and its backups. The private connections.json file holds the key, Plex token and webhook URLs.

## Connections

- In Settings → Connect, choose Plex Media Server and Sign in with Plex. Approve PlayArr on Plex, then select an accessible server and check the notification triggers. PlayArr matches Plex library locations automatically and requests a partial scan. When mounts differ, PlayArr tries the title folder under each matching video library root. Creators can use either TV or movie libraries. Use a secure plex.direct address reachable from the NAS. Test checks library access without starting a scan. Default triggers cover import, upgrade, rename, removal and file deletion, including replacement during upgrades. Explicit saved trigger lists are preserved. Folder moves request scans for both paths. Saving an older connection clears its manual section ID. Previous connections keep working until replaced or removed.
- Discord and Slack accept incoming webhook URLs. The generic webhook sends a JSON POST with EventType, Channel, Video and Title. Event types are Download, Failed and Test.
- Save first. Test saved sends a real sample message for notification agents. Disconnect removes the saved destination. Delivery is best effort, with failures reported in the server log. There is no automatic retry.

Rename Preview shows current and proposed relative filenames, unmatched files and conflicts. Import and preview leave media untouched. Select individual files and confirm Rename selected to change names. Existing destinations are never overwritten.

Add New loads details for all results. Select a result to prioritize it. TVmaze supplies show metadata and IMDb and TheTVDB links when available.

## Naming and subtitles

In Settings → Media Management, open a naming editor, type a format or insert variables at the cursor, then select Apply and Save changes. Examples use sample metadata. Existing files only change through Rename Preview and confirmation. Include matching subtitle rows when renaming.

TV episodes use the series year, episode code, quality, provider and TheTVDB series ID when available. Edit a TV show or movie to enter TheTVDB, TheMovieDB and IMDb IDs. TheMovieDB IDs are manual. The SVT programme Kurt Olssons julkalender uses the aired order of Julkalendern, season 1990. PlayArr still recognizes its older S01 filenames.

Download and import subtitles saves separate tracks beside new videos. SVT Play requests all labelled tracks. Other services use the profile languages or sv,en. A track without a language tag gets und. Use quality profile settings instead to retain per-profile behavior, including embedded subtitles.

## Profiles and system settings

Choose default profiles by service or override them on individual library items. Profiles control stream quality, audio and subtitle preferences for new downloads. Optional upgrade checks report improvements. Automatic replacement is a separate opt-in for each profile and includes imported files.

System Status shows configured storage and tool checks. Tasks provides scheduling and manual runs. Last-run details reset on restart. Events and Logs share the same records. Expiration dates depend on provider data.

Backups contain the SQLite database. Save authentication and connection files separately and keep them private. Stop PlayArr before replacing a database from a backup. Media is excluded.

Updates can check an optional HTTPS JSON feed with Version and Notes fields. No feed is bundled. Install releases manually. DSM port changes require a restart. Browser sign-in uses a session cookie and HTTP Basic remains available.

## DSM download group

After installing through Package Center, optionally run `sudo sh setup-download-group.sh` from a trusted administrator directory on the NAS. This grants PlayArr the access of the existing download group, checks the DSM share link and sets only the group owner of /volume1/download-playarr. DSM ACLs still apply. The helper uses additive membership only and stops if unsupported. Restart PlayArr when idle. For direct access, grant the PlayArr package account read/write on the required shares under Control Panel → Shared Folder → Permissions.

On DSM the share root as temporary path resolves to its incomplete subfolder. At startup saved temporary paths pointing to that root, its .incomplete child or /volume1/downloads/PlayArr/.incomplete migrate to the writable incomplete directory. No files are moved.

## DSM account selection

The standard SPK declares `sc-playarr` as both its service user and group. The PlayArr application login is independent. For an existing installation running as `PlayArr`, use the `keep-account` SPK built with the optional final argument `--keep-account`. It keeps that account and does not migrate ownership or ACLs. Set additional share access manually for the account in use.


## Library automation in build 0.1-0001

Before upgrading, run Backup in System → Tasks and download the backup. The first launch migrates the old SQLite library into shows, seasons, episodes and local_files in one transaction. The original library row is retained as a snapshot and stops receiving changes. Restore a pre-upgrade backup before downgrading.

- Run Scan from System → Tasks to discover unassigned folders, retry catalogue searches and inspect local files with ffprobe. The first scan can take time. Providers lists up to 100 recent exact matches. Availability is a catalogue observation, not proof of playback rights.
- Monitor or edit a title to choose a mode. TV shows also support Pilot, First season and Latest season. Recent includes dated videos from the last 30 days. Future queues new discoveries. Missing fills existing gaps on disk scans. All does both. Latest season uses the highest numbered season. Existing queued jobs stay queued when monitoring is turned off. Cancelling a download prevents automatic requeue until manually queued again.
- Settings → Downloads controls discovery and expiry notifications through Connect. Choose 1, 3 or 7 calendar days for queue priority, or 0 to disable priority. Confirmed dates only. Expiry never enables monitoring. Additional TV episodes from the other service require cross-service monitoring, matching TVmaze IDs, a new season/episode pair, and a TV4 token for TV4. Check availability before relying on automatic recording.
- Metadata requests use the TVDB number from a folder tag such as `{tvdb-123}` when present. Cast, directors, original title, posters, seasons and episode details depend on TVmaze coverage.
- Providers shows the last catalogue refresh this session, free space and current speed when refreshed. The TV4 test checks one programme with the configured token. It cannot certify every title in a subscription.
- Run Scan before Upgrades. For automatic replacement, use the same container as the original and set a minimum increase in vertical pixels. The replacement must pass the profile checks. A hidden hard link named `.playarr-backup-…` retains the old video beside the new file. Backups occupy space until manually removed. Never enable this for folders that should remain untouched.

## Request pacing

PlayArr spaces direct provider requests by one second per service, or two seconds for YouTube. Concurrent scans share the same in-process limits and catalogue refreshes. HTTP 403, 429 and 503 pause the affected service for at least one minute, increasing with repeated failures and respecting longer Retry-After values. The limits reset on restart. Settings → Providers shows cooldowns. The downloader has its own request delays and retry settings. Browser artwork requests and individual media fragments do not pass through the server limiter.

Library Import shows separate folder and metadata progress. Pause stops starting new lookups while active work finishes. Show all folders reveals pending and unmatched rows.


## Library and calendar

Open a library type to use Add new. Existing matches open directly. Library Import is in Settings → Media Management. Custom Download is under Queue. Completed and Failed are under History. Expiring Soon is under Wanted.

The creator template defaults to `{date} - {title}`. PlayArr appends the bracketed YouTube video ID automatically. The upload date comes from yt-dlp at download time and is omitted when unknown. Existing files are unchanged until you approve Rename Preview.

Choose Month, Week, Forecast, Day or Agenda in Calendar. Times appear when available. Select an entry or a video title to inspect its file. Confirming Remove from disk permanently deletes only that video, leaving subtitles and the library entry in place. Queue it manually to download again.

### Recover deleted files

Open a title and select **Scan disk** to check local files without contacting the provider or scheduling downloads. When the library root is reachable and the title folder has been deleted, PlayArr shows previously downloaded episodes as Missing and clears the old file details. Select Download to recreate the title folder and any configured season folder. Refresh & scan also updates the catalogue and applies monitoring rules. If the root is unavailable, check the volume and permissions before retrying.

### Library and queue

Download season queues eligible episodes across the whole season, including episodes hidden by search. Use the selection controls for a subset. Select the parent title in video details to open its library page. Home summarizes storage, health and recent activity. Library filters include favorites and tags. Review episode mapping in video details before locking a correction.

Queue controls include reordering within a service, holding and resuming jobs, and cancelling. A paused active transfer occupies a slot and can time out. Speed and remaining time depend on downloader reports. Recycle retention is optional and applies to removals through PlayArr. Files deleted outside PlayArr cannot be restored from its recycle bin.

For Chromium, unpack dist/Add-to-PlayArr.zip and load the directory as an unpacked extension. Open a supported provider page, select the extension, enter your PlayArr address and review the item in PlayArr. The extension sends a link only and does not transfer account cookies.

### Anonymous video sources

Paste an HTTPS link in Add New, or use Queue → Custom Download for a single video. TV show searches include NRK TV’s alphabetical index. Start with the first words of the Norwegian title. Partial words and some plural variants also match. DRTV, Yle, Vimeo and Twitch require direct links. Each new service has its own queue, profile, health check, schedule and limits in Settings → Sources. Monitoring checks the saved link for new entries. It cannot discover other episodes from an individual video link.

| Library | Source | Links |
| --- | --- | --- |
| TV Shows or Movies | NRK TV | tv.nrk.no series, seasons and programmes |
| TV Shows or Movies | DRTV | dr.dk/drtv series, seasons and episodes |
| TV Shows or Movies | Yle Areena | areena.yle.fi individual numeric video pages |
| Content Creators | Twitch | Channels, past broadcasts, clips and collections. Channel links open the videos list. Use /clips for clips. |
| Content Creators | Vimeo (experimental) | Public video, profile or channel links where anonymous access works. Some pages require sign-in or return 403. |

Use only material you have permission to save. These sources use no account cookies, disable geographic bypass, and exclude known live, private, DRM and audio-only items. NRK series episodes flagged as unavailable offline are shown as Streaming only. A listing is not proof of download permission or availability. Some restrictions are reported only at transfer time. PlayArr verifies video output using ffprobe before import. Select a video quality profile. Radio, podcasts and UR Play are excluded.

The optional Plex library section ID in Settings → Connect directs all enabled scans to that single section. Leave it empty for automatic folder matching. Playback progress and recent searches are kept in the current browser. Press ? for shortcuts and search history controls.
