# PlayArr API v1

The API follows the Sonarr convention of sending a key in the X-Api-Key header. It has its own routes and response format. Sign in to **Access & API** to reveal or regenerate the key. Regeneration immediately invalidates the previous key. This key can modify or remove channels. Never include it in a URL.

Set PLAYARR_URL to the server origin without /playarr, for example http://127.0.0.1:8786 over a local tunnel. For HTTPS use a trusted certificate or provide the verified server certificate to curl with --cacert. Set PLAYARR_KEY privately.

```sh
curl -fsS -H "X-Api-Key: $PLAYARR_KEY" "$PLAYARR_URL/api/v1/system/status"
curl -fsS -H "X-Api-Key: $PLAYARR_KEY" "$PLAYARR_URL/api/v1/library"
curl -fsS -H "X-Api-Key: $PLAYARR_KEY" -H 'Content-Type: application/json' \
  -d '{"URL":"@NASA"}' "$PLAYARR_URL/api/v1/preview"
```

All paths below start with /api/v1/. Successful requests return JSON. Check HTTP status before decoding. Invalid keys return 401. Finish storage setup in the web interface before making changes.

| Method | Path | Result or JSON input |
|---|---|---|
| GET | system/status | Name, version, readiness and channel count |
| GET | library | Channels with nested Videos, status and progress |
| GET | queue | Queued and downloading videos with channel IDs |
| GET | history | Current completed and failed video records, including scanned files |
| POST | preview | {"URL":"@NASA"} |
| POST | add | {"Channel":"CHANNEL_ID","Folder":"NASA","Monitor":false} |
| POST | refresh | {"Channel":"CHANNEL_ID"} |
| POST | monitor | {"Channel":"CHANNEL_ID"} toggles monitoring |
| POST | queue | {"Channel":"CHANNEL_ID","Video":"VIDEO_ID"} |
| POST | cancel | {"Channel":"CHANNEL_ID","Video":"VIDEO_ID"} cancels a waiting job |
| POST | delete | {"Channel":"CHANNEL_ID"} removes a channel without deleting media |

Use ID from preview or library for Channel and ID from Videos for Video. Read library again after a mutation for current state. Refresh may queue newly discovered uploads if monitoring is enabled. History is a snapshot, not an audit log.

GET /api/v1/recent.rss returns recent downloads as RSS. Supply the X-Api-Key header as for the other v1 endpoints.
