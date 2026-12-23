#!/usr/bin/env bash
# Runs the image the way Home Assistant does, under its AppArmor profile,
# then uploads a clip and fetches the stream.
set -euo pipefail
image=$1 admin=http://127.0.0.1:8099 work=$(mktemp -d)

finish() {
  code=$?
  docker logs loopcast-smoke || true
  echo "AppArmor denials:"
  sudo dmesg | grep 'apparmor="DENIED"' | grep loopcast || echo none
  docker rm -f loopcast-smoke >/dev/null || true
  exit $code
}
trap finish EXIT

docker run -d --name loopcast-smoke --init --security-opt apparmor=loopcast \
  -p 127.0.0.1:8098:8098 -p 127.0.0.1:8099:8099 -v "$work:/media" \
  -e LOOPCAST_DATA=/media/loopcast -e LOOPCAST_MEDIA_URL=http://127.0.0.1:8098 "$image"
curl -fsS --retry 20 --retry-delay 1 --retry-all-errors http://127.0.0.1:8098/healthz

# MPEG-4 video, so that it has to be re-encoded. The image's own ffmpeg makes it.
docker run --rm --entrypoint ffmpeg "$image" -v error -f lavfi -i testsrc2=s=640x360:r=30:d=20 \
  -f lavfi -i sine=440:d=20 -c:v mpeg4 -c:a aac -f matroska - >"$work/clip.mkv"
curl -fsS --data-binary "@$work/clip.mkv" -H 'Content-Type: application/octet-stream' "$admin/api/loops?name=smoke.mkv"
for _ in $(seq 120); do
  job=$(curl -fsS "$admin/api/job")
  [ "$(jq -r .name <<<"$job")" = "" ] && break
  sleep 1
done
jq -e '.name == "" and .error == ""' <<<"$job"

url=$(curl -fsS "$admin/api/state" | jq -er '.loops[0].url')
playlist=$(curl -fsS "$url")
echo "$playlist"
segment=$(grep -m1 '^seg/' <<<"$playlist")
curl -fsS "${url%/*}/init.mp4" "${url%/*}/$segment" >"$work/part.mp4"
docker run --rm -i --entrypoint ffprobe "$image" -v error -show_entries stream=codec_name -of csv=p=0 - \
  <"$work/part.mp4" | sort | tr '\n' ' ' | grep -x 'aac h264 '

cmp "$work/clip.mkv" "$work/loopcast/smoke.mkv" # the original, where people can find it

id=$(curl -fsS "$admin/api/state" | jq -er '.loops[0].id')
curl -fsS "$admin/api/loops/$id/poster" >"$work/poster.jpg"
[ -s "$work/poster.jpg" ]
curl -fsS -X DELETE "$admin/api/loops/$id"
[ ! -e "$work/loopcast/smoke.mkv" ]
docker restart loopcast-smoke >/dev/null # needs signals to get through
curl -fsS --retry 20 --retry-delay 1 --retry-all-errors http://127.0.0.1:8098/healthz
