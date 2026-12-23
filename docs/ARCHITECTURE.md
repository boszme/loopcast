# Architecture

## The problem

Telling a TV to replay a file leaves a gap of seconds at each loop, while the receiver reloads and buffers. Loopcast avoids replaying: the TV sees one live stream that never ends.

## Overview

```mermaid
flowchart LR
  UI[Web UI] -->|upload| I[ingest: ffmpeg, once per clip]
  I --> L[(loops on disk)]
  L --> H[hls: playlist + retiming]
  UI -->|play / stop| T[target backend]
  T -->|play_media with stream URL| HA[Home Assistant]
  HA --> CC[Chromecast]
  HA --> ATV[Apple TV]
  CC -->|fetches HLS| H
  ATV -->|fetches HLS| H
```

| Package | Job |
|---|---|
| `internal/ingest` | Packages an upload into `init.mp4` and `seg-N.m4s` |
| `internal/library` | The original videos, plus `.streams/<id>/` with the segments and `loop.json` of each loop. In Home Assistant: `/media/loopcast` |
| `internal/starter` | List and posters of the starter clips; downloads one when asked. See [STARTER_PACK.md](STARTER_PACK.md) |
| `internal/hls` | Live playlist from the clock; shifts segment timestamps |
| `internal/target` | `Backend` interface and the Home Assistant implementation |
| `internal/keeper` | Optional: remembers what is playing, and resumes it after a restart |
| `internal/supervisor` | Finds the LAN address of the media server; announces the app to the integration |
| `internal/web` | Media server (8098) and admin UI (8099) |

## How the endless stream works

Segments are numbered globally. For a loop with `S` segments, segment `q` is file `q mod S` in pass `q / S`.

When a TV asks for it, the server reads the file and adds `pass × loop length` to the start time in each `tfdt` box (and `sidx`). Only a few bytes change. The player sees timestamps that always increase, so there is no `EXT-X-DISCONTINUITY`, no decoder reset and no encoding.

The playlist is computed from `now - epoch`. The epoch is saved with the loop, so the server holds no playback state and can restart in mid-stream. It lists 30 s behind and 30 s ahead of now. A normal live stream can't publish the future; this one can, which gives the TV more to buffer.

## Making the loop length exact

Audio comes in frames of 1024 samples (21.3 ms) and rarely fits the video length. Even a 10 ms mismatch becomes half a second within an hour. So ingest:

1. Measures the video from its frames, not from the container's duration.
2. Rounds the length to a whole number of audio frames.
3. Stretches video timestamps and audio to that length, by at most 11 ms over the whole clip.
4. Encodes the audio three times in a row and keeps the middle pass. Its first frame then follows the loop's own tail, so there is no encoder warm-up at the seam.

Video is copied untouched when it is H.264, starts on a keyframe, has a keyframe at least every 10 s, and has no frames hidden by an edit list. Otherwise it is re-encoded once.

Clips longer than 10 minutes have their audio trimmed or padded by up to 11 ms instead of resampled, to limit memory use.

## Network and security

| Port | Who | Access |
|---|---|---|
| 8098 | TVs | Read-only, no login, CORS open (the Cast receiver is a web page) |
| 8099 | You | As a Home Assistant app: only the ingress proxy, which has already signed you in. Standalone: no login, so bind it to localhost or put a proxy in front |
| 8099 | The integration, if turned on | With its key, from any address on the internal network: only `GET /api/state`, `POST /api/play` and `POST /api/stop` |

As a Home Assistant app, Loopcast asks the Supervisor which address the TVs can reach: the primary interface's IPv4 address from `/network/info`, and the published port from `/addons/self/info`. The answer is cached for a minute. Standalone, set `LOOPCAST_MEDIA_URL`, because a plain container can't tell.

The [Loopcast integration](https://github.com/boszme/loopcast-integration) runs inside Home Assistant. When it is turned on in the settings, the app makes a key, keeps it in `/data/integration.json`, and sends its address and the key to Home Assistant through the Supervisor's `/discovery`. Turning it off takes the announcement back and deletes the key. It is off by default because Home Assistant logs an error for an announcement that no integration handles. See [ADR 3](adr/0003-integration.md).

`homeassistant_api` makes the app act as a Home Assistant administrator. Loopcast uses it for three things: listing players and what they are doing, starting and stopping. `hassio_api` has the default role, which can only read `/info` endpoints.

## What has been tested

- Three passes, about 80 days after the epoch: right frame count, even frame spacing, continuous audio.
- An automated test covers 44.1 kHz audio, B-frames and clips with hidden frames.
- ffmpeg as a live client, across loop points.
- As a Home Assistant app on an Odroid N2+ (`aarch64`), casting to a Chromecast, with the AppArmor profile.
- On GitHub, for every pull request: the `amd64` container under its AppArmor profile, from upload to stream (`.github/smoke.sh`).

One overnight run on a Chromecast with Google TV (4K) looked fine. Not tested: other Chromecast models, several TVs at once, and real Apple TVs.
