# Loopcast

Home Assistant app, written in Go, that turns short clips into endless HLS and casts them to TVs. Running it outside Home Assistant is secondary, mainly for development. Read `docs/ARCHITECTURE.md` before changing `internal/hls` or `internal/ingest`.

## Commands (run in `loopcast/`)

- Test: `go test ./...` (ingest tests need ffmpeg 6+ and are skipped without it)
- Check: `go vet ./... && gofmt -l .`
- Run: `LOOPCAST_DATA=./data LOOPCAST_MEDIA_URL=http://<LAN-IP>:8098 go run ./cmd/loopcast`

## Rules

- Playback never encodes. All ffmpeg work happens once, in `internal/ingest`.
- `Playlist` and `Retime` must stay pure functions of the loop and the clock or sequence number. Restarts must not disturb a playing TV.
- `Epoch`, `LoopTicks` and `Segments` never change once a loop is published. To repackage, create a new ID.
- Every loop lasts a whole number of AAC frames. Audio and video must have the same length, or they drift apart.
- The media port (8098) is open to the LAN: read-only, no secrets. Changes go through the admin port (8099).
- UI URLs stay relative, because Home Assistant ingress serves the page under a changing path.
- Standard library first. Record a new dependency in `docs/DEPENDENCIES.md` with the reason.

## Workflow

Follow `docs/WORKFLOW.md`. Whoever writes the code never changes tests, specs or CI. If one of them is wrong, stop and say so.

## Not yet verified

It runs as a Home Assistant app on an Odroid N2+ and casts to a Chromecast with Google TV (4K), with its AppArmor profile. One overnight run (0.5.0) looked fine. CI runs the `amd64` container with the same profile. Not tried: Apple TV, other Chromecast models, and more than one TV at once. Don't describe them as working until they have been tried.
