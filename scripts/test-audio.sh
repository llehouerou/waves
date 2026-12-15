#!/usr/bin/env bash
# Manual Linux playback check. Each run starts a fresh player with an empty queue.
set -euo pipefail

if [[ $# != 2 || ! -x $2 || ! -f $2 || ! $1 =~ ^(pulse|alsa)$ ]]; then
    echo "Usage: bash scripts/test-audio.sh pulse|alsa /path/to/waves" >&2
    exit 2
fi

binary=$(realpath "$2")
tmp=$(mktemp -d /tmp/waves-audio.XXXXXXXX)
trap 'rm -rf -- "$tmp"' EXIT
cd "$tmp"
mkdir tracks
ffmpeg -v error -f lavfi -i sine=frequency=440:sample_rate=44100:duration=20 -ac 2 tracks/01-low.flac
ffmpeg -v error -f lavfi -i sine=frequency=660:sample_rate=48000:duration=10 -ac 2 tracks/02-high.flac

case "$1" in
    pulse) # Do not let a working ALSA fallback mask a broken PulseAudio connection.
        export PULSE_COOKIE="${PULSE_COOKIE:-$HOME/.config/pulse/cookie}"
        export ALSA_CONFIG_PATH=/dev/null
        ;;
    alsa) # Make only this process's PulseAudio server unreachable.
        export PULSE_SERVER="unix:$tmp/no-server"
        ;;
esac

export HOME="$tmp" XDG_CONFIG_HOME="$tmp/.config" XDG_CACHE_HOME="$tmp/.cache"
export XDG_DATA_HOME="$tmp/.local/share" XDG_STATE_HOME="$tmp/.local/state"
"$binary"
