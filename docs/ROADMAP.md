# Roadmap

1. **Long run.** Cast a loop overnight and check that it is still playing smoothly.
2. **Apple TV.** Try pyatv's open fix against a real Apple TV, then choose between waiting and the sidecar.
3. **Everyday use.** Import clips already in `/media`.
4. **Home Assistant's own UI.** Start loops from dashboards and automations, with a dropdown for each TV: through MQTT, or through our own integration.
5. **Several TVs.** Different TVs can already play different loops, started one at a time. Missing: starting and stopping several at once, a clear overview of what plays where, and a test with more than one real TV.
6. **More logging.** Log plays, stops, uploads, downloads and which TVs fetch a stream, so that a problem can be understood from the app's log alone.
7. **More polished docs.** Screenshots, a short demo video and troubleshooting.
8. **Optional: native Chromecast sender**, for use without Home Assistant.

## Open questions

- Which Chromecast model? First and second generation can't play 1080p at 60 fps, so they need a 30 fps version made at ingest.
- Which tvOS version? It decides how urgent step 2 is.
- Should ingest find and fix imperfect loops, by searching for matching frames or crossfading?

## Known limits

- One upload is prepared at a time. Re-encoding 69 s of 1080p60 took about 100 s on a two-core cloud machine; a Raspberry Pi will be slower.
- Deleting a loop that is playing stops it.
