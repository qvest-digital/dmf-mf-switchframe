package clip

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zsiec/switchframe/server/codec"
)

// testdata/hevc-closed-gop.mov: HEVC with B-frames, closed GOPs and an
// IDR every 21 pictures.
//
//	ffmpeg -f lavfi -i testsrc2=size=320x180:rate=24 -t 2 -c:v libx265 \
//	  -pix_fmt yuv420p -tag:v hvc1 \
//	  -x265-params keyint=21:min-keyint=21:bframes=3:no-open-gop=1:scenecut=0 \
//	  -an hevc-closed-gop.mov
//
// Each IDR releases the pictures still waiting for reorder. A decoder that
// refused the packet after one stopped producing pictures for the rest of
// the clip: its player kept playing sound and the switcher showed the
// source offline.
func TestDecodeHEVCClosedGOP_EveryPictureComesOut(t *testing.T) {
	frames, _, err := DemuxFile("testdata/hevc-closed-gop.mov")
	require.NoError(t, err)
	require.Len(t, frames, 48)

	for _, threads := range []string{"frame-threaded", "single-threaded"} {
		t.Run(threads, func(t *testing.T) {
			newDec := codec.NewVideoDecoderForCodec
			if threads == "single-threaded" {
				newDec = codec.NewVideoDecoderForCodecSingleThread
			}
			dec, err := newDec("h265")
			if err != nil {
				t.Skipf("FFmpeg decoder not available (non-cgo build?): %v", err)
			}
			defer dec.Close()

			pictures := 0
			var annexB, input []byte
			for i, f := range frames {
				annexB = codec.WireToAnnexBInto(f.wireData, annexB[:0])
				input = annexB
				if f.isKeyframe {
					input = codec.PrependVPSSPSPPSInto(f.vps, f.sps, f.pps, annexB, nil)
				}
				_, _, _, err := dec.Decode(input)
				if err != nil {
					require.Contains(t, err.Error(), "buffering", "frame %d", i)
					continue
				}
				pictures++
			}

			drainable, ok := dec.(interface {
				SendEOS() error
				ReceiveFrame() ([]byte, int, int, error)
			})
			require.True(t, ok)
			require.NoError(t, drainable.SendEOS())
			for {
				if _, _, _, err := drainable.ReceiveFrame(); err != nil {
					break
				}
				pictures++
			}
			require.Equal(t, len(frames), pictures)
		})
	}
}
