# 1. Serve loops as endless live HLS

**Status:** accepted, 22 December 2026. Confirmed on a Chromecast with Google TV (4K) on 23 December 2026; not yet on an Apple TV.

**Context:** Home Assistant's Cast integration has no repeat mode, and replaying a file leaves a visible gap. Chromecast and Apple TV both play HLS.

**Decision:** Package each clip once as fMP4 segments. Serve a live playlist computed from the clock, and rewrite segment start times on request so that the timeline never jumps.

**Consequences:** Playback costs almost no CPU and survives server restarts. Ingest must make audio and video exactly the same length. The TV shows a live stream, so there is no seeking.
