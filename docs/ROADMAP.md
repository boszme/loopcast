# Roadmap

1. **Chromecast on real hardware.** Install the app, cast a loop and watch several loop points. This settles whether the receiver accepts the stream and the format hint sent through Home Assistant.
2. **Build and publish.** CI for tests and a multi-architecture image on GHCR, then set `image` in `config.yaml`.
3. **Apple TV.** Try pyatv's open fix against your Apple TV, then choose between waiting and the sidecar.
4. **Everyday use.** Resume after a TV or Home Assistant restart, import from the `/media` folder, upload progress, thumbnails.
5. **Optional: native Chromecast sender**, for use without Home Assistant.

## Open questions

- Which Chromecast model? First and second generation can't play 1080p at 60 fps, so they need a 30 fps version made at ingest.
- Which tvOS version? It decides how urgent step 3 is.
- Home Assistant OS, or Home Assistant in Docker? Only the first can install apps.
- Should ingest find and fix imperfect loops, by searching for matching frames or crossfading?

## Known limits

- One upload is prepared at a time. Re-encoding 69 s of 1080p60 took about 100 s on a two-core cloud machine; a Raspberry Pi will be slower.
- Deleting a loop that is playing stops it.
- No licence has been chosen.
