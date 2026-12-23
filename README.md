# Loopcast

Plays short video clips as endless, gapless loops on Chromecast and Apple TV, from a small web UI.
Runs as a Home Assistant app (formerly "add-on") or as a plain Docker container.

**Status: early, but working.** It runs on Home Assistant OS on an Odroid N2+ and has played overnight on a Chromecast with Google TV (4K). Apple TV is untested and known to be blocked on tvOS 26. See [Roadmap](docs/ROADMAP.md).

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

Needs Home Assistant OS, on `aarch64` or `amd64`. HACS does not install apps.

[![Add this repository to Home Assistant](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fboszme%2Floopcast)

Or add `https://github.com/boszme/loopcast` under Settings → Apps → App store → ⋮ → **Repositories**. Then install Loopcast from the store, start it and open its web UI. No setup is needed; see [the app's own instructions](loopcast/DOCS.md).

### From a local copy, for development

1. Install and start the **Samba share** app, then connect to it (macOS: Finder, Cmd+K, `smb://homeassistant.local`).
2. Comment out `image` in `loopcast/config.yaml`, or Home Assistant downloads the published image instead of building your copy.
3. Copy the `loopcast/` folder into the `local_apps` share (`addons` on older versions), so that `local_apps/loopcast/config.yaml` exists.
4. Open Settings → Apps → App store, then the ⋮ menu → **Check for updates**. Loopcast appears under **Local apps**.
5. Install it. Home Assistant builds the image on the device, so the first install takes several minutes.
6. Start it and open its web UI.

To test a change, copy the folder again and choose **Rebuild** on the app's page. If `config.yaml` or `apparmor.txt` changed, raise `version` and update instead. Don't run it beside the published app: both use port 8098.

## Release

1. Raise `version` in `loopcast/config.yaml`, describe the changes in `loopcast/CHANGELOG.md`, and push to `main`.
2. Wait for the tests to pass, then publish a GitHub release whose tag is exactly that version, such as `0.4.0`. This builds, signs and publishes the images. Do it right after pushing, because Home Assistant offers the update as soon as `main` has the new version.

The published image is scanned for known vulnerabilities every week. If that scan fails, a fix is available: release a new version to pick it up.

## Licence

[MIT](LICENSE). ffmpeg is a separate program with its own licence (GPL as packaged by Alpine).

## Docs

- [Architecture](docs/ARCHITECTURE.md)
- [Dependencies and tradeoffs](docs/DEPENDENCIES.md)
- [Roadmap and open questions](docs/ROADMAP.md)
- Decisions: [1. Endless HLS](docs/adr/0001-endless-hls.md), [2. Cast through Home Assistant first](docs/adr/0002-cast-through-home-assistant.md)
