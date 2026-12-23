# Roadmap

1. **Apple TV.** Try pyatv's open fix against a real Apple TV, then choose between waiting and the sidecar.
2. **Everyday use.** Import clips already in `/media`.
3. **Home Assistant's own UI.** Start loops from dashboards and automations, with a dropdown for each TV: through MQTT, or through our own integration.
4. **Several TVs.** Different TVs can already play different loops, started one at a time. Missing: starting and stopping several at once, a clear overview of what plays where, and a test with more than one real TV.
5. **More polished docs.** Screenshots, a short demo video and troubleshooting.
6. **Optional: native Chromecast sender**, for use without Home Assistant.

## Open questions

- Which tvOS version? It decides how urgent step 1 is.
- Should ingest find and fix imperfect loops, by searching for matching frames or crossfading?

## Known limits

- First and second generation Chromecasts can't play 1080p at 60 fps. They would need a 30 fps version made at ingest.
- One upload is prepared at a time. Re-encoding 69 s of 1080p60 took about 100 s on a two-core cloud machine; a Raspberry Pi will be slower.
- Deleting a loop that is playing stops it.
