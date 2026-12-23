# Dependencies and tradeoffs

Checked on 22 December 2026.

## In use

| Dependency | Why | Cost |
|---|---|---|
| Go standard library | HTTP, JSON, embedded UI, MP4 timestamp edits | We own about 100 lines of MP4 parsing |
| ffmpeg / ffprobe (6+) | Packaging and re-encoding | Largest part of the image. Check licence terms before distributing images: builds with x264 are GPL |

There are no Go modules to update.

[Eyevinn/mp4ff](https://github.com/Eyevinn/mp4ff) (MIT, v0.65.0, December 2026) is actively maintained and is the choice if we need more MP4 work. For two box types it isn't worth it yet.

## Chromecast

| Option | For | Against |
|---|---|---|
| **Home Assistant** (chosen first) | No discovery, no host networking, same code for both TVs | Needs Home Assistant |
| [vishen/go-chromecast](https://github.com/vishen/go-chromecast) | Pure Go, Apache-2.0, commits in October 2026 | Built as a command-line tool. Its `MediaItem` has no HLS segment format field, and the receiver assumes MPEG-TS without one. We would use its low-level `cast` package with our own LOAD message |
| Own Cast client | Small and exact | Protobuf, heartbeats and reconnects to maintain |

A native sender also needs mDNS discovery, which in Docker means `host_network`:

- [libp2p/zeroconf](https://github.com/libp2p/zeroconf): fork of grandcat's, last commit March 2025
- [grandcat/zeroconf](https://github.com/grandcat/zeroconf): used by go-chromecast, last release 2020
- [hashicorp/mdns](https://github.com/hashicorp/mdns): released June 2026, the most active of the three

## Apple TV

This is the main risk. We found no Go library that can send video to a current Apple TV. The Go projects we found are AirPlay receivers or old AirPlay 1 clients.

[pyatv](https://github.com/postlund/pyatv) (Python) is the usual choice and is what Home Assistant uses, but its `play_url` fails on tvOS 26 ([#2906](https://github.com/postlund/pyatv/issues/2906)). A fix that uses Apple's newer play queue is open in [#2846](https://github.com/postlund/pyatv/pull/2846). It was unmerged when last seen in November 2026.

| Option | For | Against |
|---|---|---|
| **Wait for pyatv, through Home Assistant** (chosen first) | No code | Blocked on tvOS 26 until the fix is released |
| Python sidecar with patched pyatv | Can work today; testers report HLS playing on tvOS 26 | Python in the image, own pairing flow, a fork to track |
| AirPlay 2 in Go | One language | HomeKit pairing, encryption and an undocumented protocol that Apple changes |
| Small tvOS app | Uses Apple's own player, so the most stable | Apple developer account, a second codebase, and starting it remotely needs a deep link |

## Streaming format

| Option | For | Against |
|---|---|---|
| **Live HLS, fMP4, rewritten timestamps** (chosen) | Gapless by design, no encoding, works on both TVs | Needs exact ingest |
| Same, with `EXT-X-DISCONTINUITY` | Simpler | Player may reset its decoder at each loop |
| Running ffmpeg with `-stream_loop` | Little code | One process per stream, lost on restart |
| Cast queue repeat | No streaming code | Chromecast only, may still pause |
| One very long file | Nothing to build | Gigabytes, and still ends |

## Home Assistant packaging

- Home Assistant now calls add-ons **apps**. They install from an app repository, which is a Git repository with `repository.yaml`.
- **HACS can't install apps** ([HACS FAQ](https://www.hacs.xyz/docs/faq/addons/)). It handles integrations and dashboard cards. The separate [integration](https://github.com/boszme/loopcast-integration) is installed that way, but it can't run this server.
- Apps need Home Assistant OS or a Supervisor. Home Assistant Container users would run `compose.yaml`.
- Supported architectures are `amd64` and `aarch64`. `build.yaml` is deprecated, so the Dockerfile stands alone.
