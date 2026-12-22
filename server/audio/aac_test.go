//go:build cgo

package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zsiec/switchframe/server/codec"
)

func TestAACDecoderCreation(t *testing.T) {
	dec, err := NewAACDecoder(48000, 2)
	require.NoError(t, err)
	require.NotNil(t, dec)
	defer func() { _ = dec.Close() }()

	var _ Decoder = dec
	var _ FileDecoder = dec
}

func TestAACDecoderCreationMono(t *testing.T) {
	dec, err := NewAACDecoder(48000, 1)
	require.NoError(t, err)
	require.NotNil(t, dec)
	defer func() { _ = dec.Close() }()
}

func TestAACDecoderInvalidParams(t *testing.T) {
	for _, newDecoder := range []func(int, int) (FileDecoder, error){
		func(sr, ch int) (FileDecoder, error) { return NewAACDecoder(sr, ch) },
		NewAACFileDecoder,
	} {
		_, err := newDecoder(0, 2)
		require.Error(t, err)

		_, err = newDecoder(48000, 0)
		require.Error(t, err)

		_, err = newDecoder(48000, 9)
		require.Error(t, err)
	}
}

func TestAACEncoderCreation(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	require.NotNil(t, enc)
	defer func() { _ = enc.Close() }()

	var _ Encoder = enc
}

func TestAACEncoderCreationMono(t *testing.T) {
	enc, err := NewAACEncoder(48000, 1)
	require.NoError(t, err)
	require.NotNil(t, enc)
	defer func() { _ = enc.Close() }()
}

func TestAACEncoderInvalidParams(t *testing.T) {
	_, err := NewAACEncoder(0, 2)
	require.Error(t, err)

	_, err = NewAACEncoder(48000, 0)
	require.Error(t, err)

	_, err = NewAACEncoder(48000, 7)
	require.Error(t, err)

	_, err = NewAACEncoder(48000, 9)
	require.Error(t, err)
}

func TestAACRoundTrip(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	dec, err := NewAACDecoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = dec.Close() }()

	silence := make([]float32, 1024*2)
	aac, err := enc.Encode(silence)
	require.NoError(t, err)
	require.NotEmpty(t, aac)

	pcm, err := dec.Decode(aac)
	require.NoError(t, err)
	require.Equal(t, 1024*2, len(pcm), "decoded PCM should have 1024 stereo samples")
	require.Equal(t, 2, dec.Channels())

	for i, s := range pcm {
		require.LessOrEqual(t, math.Abs(float64(s)), 0.01,
			"sample %d should be near zero, got %f", i, s)
	}
}

func TestAACRoundTripMono(t *testing.T) {
	enc, err := NewAACEncoder(48000, 1)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	dec, err := NewAACDecoder(48000, 1)
	require.NoError(t, err)
	defer func() { _ = dec.Close() }()

	silence := make([]float32, 1024)
	aac, err := enc.Encode(silence)
	require.NoError(t, err)
	require.NotEmpty(t, aac)

	pcm, err := dec.Decode(aac)
	require.NoError(t, err)
	require.Equal(t, 1024, len(pcm), "decoded PCM should have 1024 mono samples")
}

func TestAACRoundTripWithSignal(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	dec, err := NewAACDecoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = dec.Close() }()

	input := make([]float32, 1024*2)
	for i := 0; i < 1024; i++ {
		val := float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/48000))
		input[i*2] = val
		input[i*2+1] = val
	}

	var lastPCM []float32
	for i := 0; i < 10; i++ {
		aac, encErr := enc.Encode(input)
		require.NoError(t, encErr)
		require.NotEmpty(t, aac)

		pcm, decErr := dec.Decode(aac)
		require.NoError(t, decErr)
		require.Equal(t, 1024*2, len(pcm))
		lastPCM = append([]float32{}, pcm...)
	}

	var maxAbs float32
	for _, s := range lastPCM {
		if abs := float32(math.Abs(float64(s))); abs > maxAbs {
			maxAbs = abs
		}
	}
	require.Greater(t, maxAbs, float32(0.01), "decoded signal should not be silent")
}

// Callers take one frame per call, from the first call on, and label it as
// the ADTS header says.
func TestAACEncoderOneADTSFramePerCall(t *testing.T) {
	for channels := 1; channels <= 6; channels++ {
		t.Run(fmt.Sprint(channels), func(t *testing.T) {
			enc, err := NewAACEncoder(48000, channels)
			require.NoError(t, err)
			defer func() { _ = enc.Close() }()

			dec, err := NewAACDecoder(48000, channels)
			require.NoError(t, err)
			defer func() { _ = dec.Close() }()

			pcm := make([]float32, 1024*channels)
			for f := 0; f < 50; f++ {
				for i := range pcm {
					pcm[i] = float32(0.3 * math.Sin(float64(f*1024+i/channels)/7))
				}
				aac, err := enc.Encode(pcm)
				require.NoError(t, err)

				require.Equal(t, 7, codec.ADTSHeaderLen(aac), "frame %d", f)
				require.Equal(t, len(aac), codec.ADTSFrameLen(aac), "frame %d", f)
				sampleRate, ch := codec.ParseADTSInfo(aac)
				require.Equal(t, 48000, sampleRate)
				require.Equal(t, channels, ch)
				require.Equal(t, byte(1), aac[2]>>6, "profile AAC-LC")

				out, err := dec.Decode(aac)
				require.NoError(t, err)
				require.Len(t, out, 1024*channels, "frame %d", f)
				require.Equal(t, channels, dec.Channels())
			}
		})
	}
}

// The mixer downmixes and routes by position, so a channel must come out
// where it went in, in WAV order.
func TestAACChannelOrder(t *testing.T) {
	// The fourth tone of 5.1 is the LFE, which carries low frequencies only.
	tones := map[int][]float64{
		3: {400, 900, 1500},
		4: {400, 900, 1500, 2300},
		5: {400, 900, 1500, 2300, 3100},
		6: {400, 900, 1500, 80, 2300, 3100},
	}
	for channels := 3; channels <= 6; channels++ {
		t.Run(fmt.Sprint(channels), func(t *testing.T) {
			enc, err := NewAACEncoder(48000, channels)
			require.NoError(t, err)
			defer func() { _ = enc.Close() }()

			dec, err := NewAACDecoder(48000, channels)
			require.NoError(t, err)
			defer func() { _ = dec.Close() }()

			out := make([][]float32, channels)
			pcm := make([]float32, 1024*channels)
			for f := 0; f < 30; f++ {
				for i := 0; i < 1024; i++ {
					for c, hz := range tones[channels] {
						pcm[i*channels+c] = float32(0.4 * math.Sin(2*math.Pi*hz*float64(f*1024+i)/48000))
					}
				}
				aac, err := enc.Encode(pcm)
				require.NoError(t, err)
				decoded, err := dec.Decode(aac)
				require.NoError(t, err)
				require.Len(t, decoded, 1024*channels)
				if f < 5 {
					continue
				}
				for i, s := range decoded {
					out[i%channels] = append(out[i%channels], s)
				}
			}

			for c, got := range out {
				for other, hz := range tones[channels] {
					if other == c {
						require.InDelta(t, 0.4, toneAmp(got, hz), 0.1, "channel %d: %v Hz", c, hz)
					} else {
						require.Less(t, toneAmp(got, hz), 0.05, "channel %d: %v Hz", c, hz)
					}
				}
			}
		})
	}
}

func TestAACEncoderWrongFrameSize(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	_, err = enc.Encode(make([]float32, 100))
	require.Error(t, err)
}

// Samples outside [-1, 1], or not a number, must neither fail the encoder nor
// leave the decoded range.
func TestAACOutOfRangeInput(t *testing.T) {
	enc, err := NewAACEncoder(48000, 1)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	dec, err := NewAACDecoder(48000, 1)
	require.NoError(t, err)
	defer func() { _ = dec.Close() }()

	pcm := make([]float32, 1024)
	for i := range pcm {
		pcm[i] = float32(4 * math.Sin(float64(i)/7))
	}
	pcm[0] = float32(math.NaN())
	pcm[1] = float32(math.Inf(1))
	for f := 0; f < 5; f++ {
		aac, err := enc.Encode(pcm)
		require.NoError(t, err)
		out, err := dec.Decode(aac)
		require.NoError(t, err)
		for _, s := range out {
			require.LessOrEqual(t, math.Abs(float64(s)), 1.0)
		}
	}
}

func TestAACDecoderInvalidData(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	dec, err := NewAACDecoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = dec.Close() }()

	_, err = dec.Decode([]byte{0xFF, 0xFF, 0x00, 0x00, 0x01, 0x02, 0x03, 0x04})
	require.Error(t, err)
	_, err = dec.Decode(nil)
	require.Error(t, err)

	aac, err := enc.Encode(make([]float32, 1024*2))
	require.NoError(t, err)
	pcm, err := dec.Decode(aac)
	require.NoError(t, err, "a bad frame must not break the decoder")
	require.Len(t, pcm, 1024*2)
}

func TestAACDecoderTwoFramesInOnePacket(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	dec, err := NewAACDecoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = dec.Close() }()

	first, err := enc.Encode(make([]float32, 1024*2))
	require.NoError(t, err)
	second, err := enc.Encode(make([]float32, 1024*2))
	require.NoError(t, err)

	for _, packet := range [][]byte{append(first, second...), first, second} {
		pcm, err := dec.Decode(packet)
		require.NoError(t, err)
		require.Len(t, pcm, 1024*2)
	}
}

func TestAACDoubleClose(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	require.NoError(t, enc.Close())
	require.NoError(t, enc.Close())

	dec, err := NewAACDecoder(48000, 2)
	require.NoError(t, err)
	require.NoError(t, dec.Close())
	require.NoError(t, dec.Close())
}

func TestAACDecoderConcurrentClose(t *testing.T) {
	dec, err := NewAACDecoder(48000, 2)
	require.NoError(t, err)

	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			_ = dec.Close()
		}()
	}
	wg.Wait()
}

func TestAACEncoderConcurrentClose(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)

	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			_ = enc.Close()
		}()
	}
	wg.Wait()
}

func TestAACDecoderDecodeAfterClose(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	aac, err := enc.Encode(make([]float32, 1024*2))
	require.NoError(t, err)

	dec, err := NewAACDecoder(48000, 2)
	require.NoError(t, err)
	require.NoError(t, dec.Close())

	_, err = dec.Decode(aac)
	require.Error(t, err)
	require.Contains(t, err.Error(), "closed")
}

func TestAACEncoderEncodeAfterClose(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	require.NoError(t, enc.Close())

	_, err = enc.Encode(make([]float32, 1024*2))
	require.Error(t, err)
	require.Contains(t, err.Error(), "closed")
}

const aacBurstOnset = 10 * 1024

// aacBurstFrame is frame f of a stereo stream that is silent but for a 10 ms
// tone burst starting at sample aacBurstOnset.
func aacBurstFrame(f int) []float32 {
	pcm := make([]float32, 2048)
	for i := 0; i < 1024; i++ {
		if s := f*1024 + i; s >= aacBurstOnset && s < aacBurstOnset+480 {
			v := float32(0.8 * math.Sin(2*math.Pi*1000*float64(s-aacBurstOnset)/48000))
			pcm[2*i], pcm[2*i+1] = v, v
		}
	}
	return pcm
}

// The encoder delay reported is how far its frames lag their PCM: a tone
// burst decoded by the FFmpeg CLI, whose AAC decoder adds no delay of its
// own, comes out exactly Delay samples later than it went in. A wrong value
// shifts every output's program audio against video.
func TestAACEncoderDelayMatchesDecodedStream(t *testing.T) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found")
	}
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	var adts []byte
	for f := 0; f < 30; f++ {
		aac, err := enc.Encode(aacBurstFrame(f))
		require.NoError(t, err)
		adts = append(adts, aac...)
	}
	require.Equal(t, 2048, enc.Delay())

	path := filepath.Join(t.TempDir(), "burst.aac")
	require.NoError(t, os.WriteFile(path, adts, 0o644))
	raw, err := exec.Command(ffmpegPath, "-v", "error", "-i", path, "-ac", "1", "-f", "s16le", "-").Output()
	require.NoError(t, err)

	first := -1
	for i := 0; i+1 < len(raw); i += 2 {
		if v := int16(binary.LittleEndian.Uint16(raw[i:])); v > 1600 || v < -1600 {
			first = i / 2
			break
		}
	}
	require.GreaterOrEqual(t, first, 0, "the burst decodes")
	// The burst rises from zero, so its first sample above the threshold
	// sits a few samples in.
	require.InDelta(t, aacBurstOnset+enc.Delay(), first, 8)
}

func TestAACRoundTripDelay(t *testing.T) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = enc.Close() }()

	dec, err := NewAACFileDecoder(48000, 2)
	require.NoError(t, err)
	defer func() { _ = dec.Close() }()

	var left []float32
	for f := 0; f < 30; f++ {
		aac, err := enc.Encode(aacBurstFrame(f))
		require.NoError(t, err)
		pcm, err := dec.Decode(aac)
		require.NoError(t, err)
		for i := 0; i+1 < len(pcm); i += 2 {
			left = append(left, pcm[i])
		}
	}

	first := -1
	for i, v := range left {
		if v > 0.05 || v < -0.05 {
			first = i
			break
		}
	}
	require.GreaterOrEqual(t, first, 0, "the burst decodes")
	require.InDelta(t, aacBurstOnset+enc.Delay()+dec.OutputDelay(), first, 8)
}

func BenchmarkAACEncode(b *testing.B) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(b, err)
	defer func() { _ = enc.Close() }()

	pcm := make([]float32, 1024*2)
	for i := range pcm {
		pcm[i] = float32(0.5 * math.Sin(2*math.Pi*1000*float64(i/2)/48000))
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := enc.Encode(pcm); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAACDecode(b *testing.B) {
	enc, err := NewAACEncoder(48000, 2)
	require.NoError(b, err)
	defer func() { _ = enc.Close() }()

	dec, err := NewAACDecoder(48000, 2)
	require.NoError(b, err)
	defer func() { _ = dec.Close() }()

	pcm := make([]float32, 1024*2)
	for i := range pcm {
		pcm[i] = float32(0.5 * math.Sin(2*math.Pi*1000*float64(i/2)/48000))
	}
	aac, err := enc.Encode(pcm)
	require.NoError(b, err)

	b.ReportAllocs()
	for b.Loop() {
		if _, err := dec.Decode(aac); err != nil {
			b.Fatal(err)
		}
	}
}
