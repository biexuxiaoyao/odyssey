#!/bin/bash
# Odyssey teaching video assembly script
# Generates a silent slideshow video from slides + diagrams + terminal demo.
# Add voiceover with: ffmpeg -i odyssey-teaching.mp4 -i voiceover.wav -c:v copy -c:a aac -shortest odyssey-final.mp4

set -e
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"
OUT="odyssey-teaching.mp4"
W=1920
H=1080

echo "=== Odyssey Teaching Video Assembly ==="
echo ""

# Function: convert a PNG slide to a video segment of given duration
slide_to_video() {
    local input="$1"
    local duration="$2"
    local output="$3"
    ffmpeg -y -loop 1 -i "$input" \
        -f lavfi -i "color=c=#1a1a2e:s=${W}x${H}:d=${duration}" \
        -filter_complex "[0]scale=iw*min(${W}/iw\,${H}/ih):ih*min(${W}/iw\,${H}/ih)[scaled];[1][scaled]overlay=(W-w)/2:(H-h)/2" \
        -c:v libx264 -t "$duration" -pix_fmt yuv420p -framerate 30 "$output" 2>/dev/null
}

echo "[1/10] Title slide (5s)..."
slide_to_video "slide-00-title.png" 5 s00.mp4

echo "[2/10] Problem statement (10s)..."
slide_to_video "slide-01-problem.png" 10 s01.mp4

echo "[3/10] Architecture slide (15s)..."
slide_to_video "slide-02-architecture.png" 15 s02.mp4

echo "[4/10] Architecture diagram (12s)..."
slide_to_video "architecture.png" 12 s03.mp4

echo "[5/10] Execution flow (12s)..."
slide_to_video "slide-03-flow.png" 12 s04.mp4

echo "[6/10] FSM + Plugin model (15s)..."
slide_to_video "slide-04-fsm.png" 15 s05.mp4

echo "[7/10] Guard-Hook-Quality pipeline (12s)..."
slide_to_video "guard-hook-quality.png" 12 s06.mp4

echo "[8/10] Checkpoint + Recovery (12s)..."
slide_to_video "slide-05-checkpoint.png" 12 s07.mp4

echo "[9/10] Idempotency (10s)..."
slide_to_video "slide-06-idempotency.png" 10 s08.mp4

echo "[10/10] Summary (8s)..."
slide_to_video "slide-07-summary.png" 8 s09.mp4

# Terminal demo: create a simple terminal frame
echo "[bonus] Terminal demo frame (5s)..."
ffmpeg -y -f lavfi -i "color=c=black:s=${W}x${H}:d=5" \
    -filter_complex "drawbox=x=20:y=20:w=${W}-40:h=${H}-40:color=#00ff00@0.1:t=2" \
    -c:v libx264 -t 5 -pix_fmt yuv420p -framerate 30 s10_term.mp4 2>/dev/null

echo ""
echo "Assembling final video..."

# Create concat list
rm -f concat-list.txt
for f in s00.mp4 s01.mp4 s02.mp4 s03.mp4 s04.mp4 s05.mp4 s06.mp4 s07.mp4 s08.mp4 s09.mp4 s10_term.mp4; do
    echo "file '$f'" >> concat-list.txt
done

ffmpeg -y -f concat -safe 0 -i concat-list.txt -c copy "$OUT" 2>/dev/null

# Cleanup
rm -f s00.mp4 s01.mp4 s02.mp4 s03.mp4 s04.mp4 s05.mp4 s06.mp4 s07.mp4 s08.mp4 s09.mp4 s10_term.mp4 concat-list.txt

echo ""
echo "Done! Output: $OUT"
echo "Duration: ~116 seconds (silent slideshow)"
echo ""
echo "=== Next Steps ==="
echo "1. Add voiceover:"
echo "   ffmpeg -i $OUT -i voiceover.wav -c:v copy -c:a aac -shortest odyssey-final.mp4"
echo ""
echo "2. Or record terminal demo separately and insert:"
echo "   ffmpeg -i $OUT -i terminal-recording.mp4 -filter_complex ... odyssey-with-demo.mp4"
echo ""
echo "3. For high-quality production, use Keynote / DaVinci Resolve to edit."
