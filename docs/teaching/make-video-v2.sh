#!/bin/bash
# V2: Assemble video using edge-tts neural voiceover segments
# Run after: python3 generate-neural-voiceover.py
set -e

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"
W=1920
H=1080
BUILD="build"

# Slide files must match order in generate-neural-voiceover.py
SLIDES=(
    "slide-00-title.png"
    "slide-01-problem.png"
    "slide-02-architecture.png"
    "architecture.png"
    "slide-03-flow.png"
    "slide-04-fsm.png"
    "guard-hook-quality.png"
    "slide-05-checkpoint.png"
    "slide-06-idempotency.png"
    "slide-07-summary.png"
)

echo "═══════════════════════════════════════════════════"
echo "  Odyssey Teaching Video — Neural Voiceover V2"
echo "═══════════════════════════════════════════════════"
echo ""

# --- Phase 1: Create slide videos matching audio durations ---
echo "=== Phase 1: Slide Videos ==="

rm -f "$BUILD/video-list.txt" "$BUILD/audio-list.txt"

for i in $(seq 0 9); do
    s=$(printf "s%02d" $i)
    slide="${SLIDES[$i]}"
    dur=$(ffprobe -v quiet -show_entries format=duration -of csv=p=0 "$BUILD/${s}.wav")
    dur_rounded=$(printf "%.3f" "$dur")

    printf "  [%d/10] %s → %s.mp4 (%.1fs)..." "$((i+1))" "$slide" "$s" "$dur_rounded"

    ffmpeg -y -loop 1 -i "$slide" \
        -f lavfi -i "color=c=#1a1a2e:s=${W}x${H}:d=${dur_rounded}" \
        -filter_complex "[0]scale=iw*min(${W}/iw\,${H}/ih):ih*min(${W}/iw\,${H}/ih)[scaled];[1][scaled]overlay=(W-w)/2:(H-h)/2" \
        -c:v libx264 -t "$dur_rounded" -pix_fmt yuv420p -r 30 "$BUILD/${s}.mp4" 2>/dev/null

    echo "file '${s}.mp4'" >> "$BUILD/video-list.txt"
    echo "file '${s}.wav'" >> "$BUILD/audio-list.txt"

    echo " done"
done

# --- Phase 2: Concatenate ---
echo ""
echo "=== Phase 2: Assembly ==="

# Concat video
echo "  Concatenating video..."
ffmpeg -y -f concat -safe 0 -i "$BUILD/video-list.txt" -c copy "$BUILD/video-only.mp4" 2>/dev/null

# Concat audio
echo "  Concatenating audio..."
ffmpeg -y -f concat -safe 0 -i "$BUILD/audio-list.txt" -c:a pcm_s16le "$BUILD/audio-only.wav" 2>/dev/null

# Mux
echo "  Muxing final video..."
ffmpeg -y -i "$BUILD/video-only.mp4" -i "$BUILD/audio-only.wav" \
    -c:v copy -c:a aac -b:a 192k -shortest "odyssey-teaching-v2.mp4" 2>/dev/null

DUR=$(ffprobe -v quiet -show_entries format=duration -of csv=p=0 "odyssey-teaching-v2.mp4")
SIZE=$(ls -lh "odyssey-teaching-v2.mp4" | awk '{print $5}')

echo ""
echo "═══════════════════════════════════════════════════"
echo "  Done! odyssey-teaching-v2.mp4"
echo "  Duration: ${DUR}s (~$(printf "%.0f" "$(echo "$DUR / 60" | bc)") min)"
echo "  Size:     $SIZE"
echo "  3 neural voices, natural pacing"
echo "═══════════════════════════════════════════════════"
echo ""
echo "  Open: open odyssey-teaching-v2.mp4"
