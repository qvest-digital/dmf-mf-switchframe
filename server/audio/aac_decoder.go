//go:build cgo

package audio

/*
#include <libavcodec/avcodec.h>
#include <libavutil/frame.h>
#include <libavutil/samplefmt.h>

// avaacdec_t wraps the libavcodec AAC decoder and its reused frame and packet.
typedef struct {
	AVCodecContext* ctx;
	AVFrame* frame;
	AVPacket* pkt;
} avaacdec_t;

static void avaacdec_close(avaacdec_t* h) {
	avcodec_free_context(&h->ctx);
	av_frame_free(&h->frame);
	av_packet_free(&h->pkt);
}

static int avaacdec_init(avaacdec_t* h) {
	// The float decoder; no extradata, as ADTS carries the configuration.
	const AVCodec* codec = avcodec_find_decoder_by_name("aac");
	if (!codec) {
		return AVERROR_DECODER_NOT_FOUND;
	}
	h->ctx = avcodec_alloc_context3(codec);
	h->frame = av_frame_alloc();
	h->pkt = av_packet_alloc();
	if (!h->ctx || !h->frame || !h->pkt) {
		return AVERROR(ENOMEM);
	}
	h->ctx->thread_count = 1;
	return avcodec_open2(h->ctx, codec, NULL);
}

static int avaacdec_open(avaacdec_t* h) {
	int err = avaacdec_init(h);
	if (err < 0) {
		avaacdec_close(h);
	}
	return err;
}

// avaacdec_decode decodes one ADTS frame into interleaved float PCM in the
// decoder's native channel order, which is WAV order. *samples is the total
// over all channels, 0 if the decoder returned no frame.
static int avaacdec_decode(avaacdec_t* h, uint8_t* aac_data, int aac_size,
                           float* pcm_out, int pcm_out_size,
                           int* samples, int* channels) {
	int err;
	*samples = 0;
	*channels = 0;

	// Decode racing Close finds the handle already freed.
	if (!h->ctx || !h->frame || !h->pkt) {
		return AVERROR(EINVAL);
	}

	// Without pkt->buf the decoder copies the data, so no reference to the
	// caller's memory outlives this call.
	h->pkt->data = aac_data;
	h->pkt->size = aac_size;
	err = avcodec_send_packet(h->ctx, h->pkt);
	h->pkt->data = NULL;
	h->pkt->size = 0;
	if (err < 0) {
		return err;
	}

	err = avcodec_receive_frame(h->ctx, h->frame);
	if (err == AVERROR(EAGAIN)) {
		return 0;
	}
	if (err < 0) {
		return err;
	}

	int ch = h->frame->ch_layout.nb_channels;
	int n = h->frame->nb_samples;
	if (h->frame->format != AV_SAMPLE_FMT_FLTP || n * ch > pcm_out_size) {
		err = AVERROR_INVALIDDATA;
	} else {
		for (int c = 0; c < ch; c++) {
			const float* plane = (const float*)h->frame->extended_data[c];
			for (int i = 0; i < n; i++) {
				float s = plane[i];
				if (s > 1.0f) {
					s = 1.0f;
				} else if (s < -1.0f) {
					s = -1.0f;
				}
				pcm_out[i * ch + c] = s;
			}
		}
		*samples = n * ch;
		*channels = ch;
		err = 0;
	}
	av_frame_unref(h->frame);

	// Frames left over from a packet holding several would make the decoder
	// refuse the next one. They are dropped: every caller passes one frame per
	// call and expects one frame's samples back.
	while (avcodec_receive_frame(h->ctx, h->frame) >= 0) {
		av_frame_unref(h->frame);
	}
	return err;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"
)

// AACDecoder wraps the libavcodec AAC decoder (ADTS input) and implements
// FileDecoder. It decodes ADTS-framed AAC data to interleaved float32 PCM.
//
// The decoder reuses internal buffers across calls. Callers must copy or
// consume the returned []float32 before the next Decode() call.
type AACDecoder struct {
	handle       C.avaacdec_t
	lastChannels atomic.Int32 // channel count reported by the most recent successful Decode
	closed       atomic.Bool
	closeOnce    sync.Once
	outBuf       []float32 // reusable output buffer, filled from C
	frameCount   uint32    // counts decoded frames (0-sample priming frames are expected early)
}

// NewAACDecoder creates a new AAC decoder for the given sample rate and
// channel count. The stream's ADTS headers decide the format of the output.
func NewAACDecoder(sampleRate, channels int) (*AACDecoder, error) {
	if sampleRate <= 0 {
		return nil, fmt.Errorf("invalid sample rate: %d", sampleRate)
	}
	if channels < 1 || channels > 8 {
		return nil, fmt.Errorf("invalid channel count: %d (must be 1-8)", channels)
	}
	initAVLogLevel()

	d := &AACDecoder{outBuf: make([]float32, 2048*8)}
	if rc := C.avaacdec_open(&d.handle); rc < 0 {
		return nil, fmt.Errorf("failed to open AAC decoder: code %d", int(rc))
	}
	return d, nil
}

// NewAACFileDecoder creates an AAC decoder for audio read from a file: the
// same decoder as for live input, as it adds no delay of its own.
func NewAACFileDecoder(sampleRate, channels int) (FileDecoder, error) {
	d, err := NewAACDecoder(sampleRate, channels)
	if err != nil {
		return nil, err
	}
	return d, nil
}

// OutputDelay returns how many samples per channel the decoder delays its
// output by beyond the stream's own: none.
func (d *AACDecoder) OutputDelay() int {
	return 0
}

// Decode decodes an ADTS-framed AAC frame into interleaved float32 PCM.
func (d *AACDecoder) Decode(aacFrame []byte) ([]float32, error) {
	if d.closed.Load() {
		return nil, errors.New("decoder is closed")
	}
	if len(aacFrame) == 0 {
		return nil, errors.New("empty AAC frame")
	}

	var samples, channels C.int
	rc := C.avaacdec_decode(
		&d.handle,
		(*C.uint8_t)(unsafe.Pointer(&aacFrame[0])),
		C.int(len(aacFrame)),
		(*C.float)(unsafe.Pointer(&d.outBuf[0])),
		C.int(cap(d.outBuf)),
		&samples,
		&channels,
	)
	if rc < 0 {
		return nil, fmt.Errorf("AAC decode error: code %d", int(rc))
	}

	n := int(samples)
	d.frameCount++
	if n == 0 {
		// Nil without an error for the first 2 frames, so callers can skip
		// priming gracefully instead of logging decode errors.
		if d.frameCount <= 2 {
			return nil, nil
		}
		return nil, errors.New("decoder produced no samples")
	}
	d.lastChannels.Store(int32(channels))
	return d.outBuf[:n], nil
}

// Channels returns the interleaved channel count of the most recent
// successful Decode. Returns 0 before the first non-empty decode.
func (d *AACDecoder) Channels() int {
	return int(d.lastChannels.Load())
}

// Close releases the decoder resources. Safe to call multiple times
// and concurrently from multiple goroutines.
func (d *AACDecoder) Close() error {
	d.closeOnce.Do(func() {
		d.closed.Store(true)
		C.avaacdec_close(&d.handle)
	})
	return nil
}
