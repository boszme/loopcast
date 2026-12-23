# Starter pack

Ready-made clips that people can add from the Loopcast page. The app contains only the list and the posters. The videos are files of a GitHub release, downloaded when someone presses **Add**.

## What a clip needs

- **A clean loop.** The last frame leads into the first, and the sound does too. Loopcast adds no gap, but it doesn't hide a jump either.
- **A licence that allows redistribution**, because we publish the file ourselves. Record who made it and where it is from in `credit`; the page doesn't show it.
- **H.264, `yuv420p`, 1080p, a keyframe at least every 4 seconds, at most 200 MB.** Other formats work, but every user's device would have to re-encode them. 30 fps also plays on old Chromecasts; 60 fps doesn't.
- **Sound** is optional. AAC, 48 kHz stereo.

To encode a master that way:

```sh
ffmpeg -i master.mov -c:v libx264 -preset slow -crf 20 -pix_fmt yuv420p \
  -force_key_frames 'expr:gte(t,n_forced*4)' -sc_threshold 0 \
  -c:a aac -b:a 192k -ar 48000 -ac 2 -movflags +faststart fireplace.mp4
```

## Adding clips

Name each file `<id>.mp4`. The ID is 3 to 40 lowercase letters, digits and hyphens, and never changes. Run this in the repository for each clip; it makes the poster and adds the clip to the list:

```sh
file=~/clips/fireplace.mp4 name="Fireplace" \
  description="Flames curl around stacked logs over a bed of glowing embers." \
  licence="CC0 1.0" credit="Jane Doe, example.com" tag=starter-1

id=$(basename "$file" .mp4) pack=loopcast/internal/starter/pack
ffmpeg -v error -y -i "$file" -vf "thumbnail=30,scale=640:360:force_original_aspect_ratio=increase,crop=640:360" \
  -frames:v 1 -update 1 -q:v 5 "$pack/$id.jpg"
jq --arg id "$id" --arg name "$name" --arg description "$description" --arg licence "$licence" --arg credit "$credit" \
  --arg url "https://github.com/boszme/loopcast/releases/download/$tag/$id.mp4" \
  --arg sha256 "$(shasum -a 256 "$file" | cut -d' ' -f1)" --argjson bytes "$(wc -c <"$file")" \
  '. + [{$id, $name, $description, $bytes, $sha256, $url, $licence, $credit}]' "$pack/pack.json" >"$pack/new" && mv "$pack/new" "$pack/pack.json"
```

`go test ./internal/starter` (in `loopcast/`) checks the list and the posters.

Then publish the videos, **before** the app version that lists them:

```sh
gh release create starter-1 ~/clips/*.mp4 --latest=false --title "Starter clips 1" --notes "Videos for the Loopcast app. Nothing to install here."
```

Never replace or delete a published file: installed apps expect exactly that one. Put new or corrected clips in `starter-2`, and so on.
