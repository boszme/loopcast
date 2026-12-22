# Loopcast

Plays short video clips as endless, gapless loops on Chromecast and Apple TV, from a small web UI.
Runs as a Home Assistant app (formerly "add-on") or as a plain Docker container.

**Status: early prototype.** The looping engine is tested. Casting to real TVs is not, and Apple TV is known to be blocked on tvOS 26. See [Roadmap](docs/ROADMAP.md).

## Run it locally

Needs Go 1.25+ and ffmpeg 6+.

```sh
cd loopcast
go test ./...
LOOPCAST_DATA=./data LOOPCAST_MEDIA_URL=http://<your-LAN-IP>:8098 go run ./cmd/loopcast
```

Open http://localhost:8099, upload a clip, then open its stream URL in Safari or VLC.
Add `HA_URL` and `HA_TOKEN` to cast through an existing Home Assistant.

## Install in Home Assistant

For development, copy the `loopcast/` folder into Home Assistant's local apps folder. After publishing, add this repository's URL in the app store. HACS does not install apps.

## Docs

- [Architecture](docs/ARCHITECTURE.md)
- [Dependencies and tradeoffs](docs/DEPENDENCIES.md)
- [Roadmap and open questions](docs/ROADMAP.md)
- Decisions: [1. Endless HLS](docs/adr/0001-endless-hls.md), [2. Cast through Home Assistant first](docs/adr/0002-cast-through-home-assistant.md)
