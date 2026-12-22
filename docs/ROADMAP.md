# Roadmap

1. **Publish.** Make the first release, then set `image` in `config.yaml`.
2. **Long run.** Cast a loop overnight and check that it is still playing smoothly.
3. **AppArmor profile.** Confirm on a real Home Assistant that nothing Loopcast needs is blocked.
4. **Apple TV.** Try pyatv's open fix against a real Apple TV, then choose between waiting and the sidecar.
5. **Everyday use.** Resume after a TV or Home Assistant restart, import clips already in `/media`, thumbnails.
6. **Optional: native Chromecast sender**, for use without Home Assistant.

## Open questions

- Which Chromecast model? First and second generation can't play 1080p at 60 fps, so they need a 30 fps version made at ingest.
- Which tvOS version? It decides how urgent step 4 is.
- Should ingest find and fix imperfect loops, by searching for matching frames or crossfading?

## Known limits

- One upload is prepared at a time. Re-encoding 69 s of 1080p60 took about 100 s on a two-core cloud machine; a Raspberry Pi will be slower.
- Deleting a loop that is playing stops it.
