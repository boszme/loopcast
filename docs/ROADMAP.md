# Roadmap

1. **Apple TV.** Try pyatv's open fix against a real Apple TV, then choose between waiting and the sidecar.
2. **Everyday use.** Import clips already in `/media`.
3. **Home Assistant's own UI.** The [integration](https://github.com/boszme/loopcast-integration) has a dropdown for each TV. It works in one home so far. Next: add the loops with their pictures to the media browser.
4. **Separate sound.** Play calm music or other ambient sound with any loop, such as music with the aquarium. The two have different lengths, so they shouldn't be cut to match: each keeps its own loop, and HLS can offer the sound as a separate audio stream beside the video. Nothing is encoded during playback, and the pair rarely repeats in the same way. To find out first: whether Chromecasts play this without gaps. If they don't, mix the sound into a longer copy of the clip when it is added. Also needed: a volume or mute choice for the clip's own sound, and music with a licence that allows sharing.
5. **Several TVs.** Different TVs can already play different loops, started one at a time. Missing: starting and stopping several at once, a clear overview of what plays where, and a test with more than one real TV.
6. **More polished docs.** Screenshots, a short demo video and troubleshooting.
7. **Optional: native Chromecast sender**, for use without Home Assistant.

## Open questions

- Which tvOS version? It decides how urgent step 1 is.
- Should ingest find and fix imperfect loops, by searching for matching frames or crossfading?

## Known limits

- First and second generation Chromecasts can't play 1080p at 60 fps. They would need a 30 fps version made at ingest.
- One upload is prepared at a time. Re-encoding 69 s of 1080p60 took about 100 s on a two-core cloud machine; a Raspberry Pi will be slower.
- Deleting a loop that is playing stops it.
