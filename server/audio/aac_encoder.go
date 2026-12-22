//go:build cgo

package audio

/*
#include <libavcodec/avcodec.h>
#include <libavutil/channel_layout.h>
#include <libavutil/frame.h>
#include <libavutil/samplefmt.h>
#include <string.h>

// AV_PROFILE_AAC_LOW was introduced in FFmpeg 6.1.
// Older versions (e.g. Debian bookworm's libavcodec59) use FF_PROFILE_AAC_LOW.
#ifndef AV_PROFILE_AAC_LOW
#define AV_PROFILE_AAC_LOW FF_PROFILE_AAC_LOW
#endif

// avaacenc_t wraps the libavcodec AAC encoder and its reused frame and packet.
typedef struct {
	AVCodecContext* ctx;
	AVFrame* frame;
	AVPacket* pkt;
	int64_t pts; // samples per channel sent so far
} avaacenc_t;

static void avaacenc_close(avaacenc_t* h) {
	avcodec_free_context(&h->ctx);
	av_frame_free(&h->frame);
	av_packet_free(&h->pkt);
}

static int avaacenc_init(avaacenc_t* h, int sample_rate, int channels, int bitrate) {
	// Native order of these layouts is WAV order, and each has its own ADTS
	// channel configuration. The "side" variants would be signalled in a
	// program config element instead.
	static const AVChannelLayout layouts[] = {
		AV_CHANNEL_LAYOUT_MONO,
		AV_CHANNEL_LAYOUT_STEREO,
		AV_CHANNEL_LAYOUT_SURROUND,
		AV_CHANNEL_LAYOUT_4POINT0,
		AV_CHANNEL_LAYOUT_5POINT0_BACK,
		AV_CHANNEL_LAYOUT_5POINT1_BACK,
	};
	int err;

	const AVCodec* codec = avcodec_find_encoder_by_name("aac");
	if (!codec) {
		return AVERROR_ENCODER_NOT_FOUND;
	}
	h->ctx = avcodec_alloc_context3(codec);
	h->frame = av_frame_alloc();
	h->pkt = av_packet_alloc();
	if (!h->ctx || !h->frame || !h->pkt) {
		return AVERROR(ENOMEM);
	}

	h->ctx->sample_fmt = AV_SAMPLE_FMT_FLTP;
	h->ctx->sample_rate = sample_rate;
	h->ctx->bit_rate = bitrate;
	h->ctx->profile = AV_PROFILE_AAC_LOW;
	h->ctx->time_base = (AVRational){1, sample_rate};
	if ((err = av_channel_layout_copy(&h->ctx->ch_layout, &layouts[channels - 1])) < 0) {
		return err;
	}
	if ((err = avcodec_open2(h->ctx, codec, NULL)) < 0) {
		return err;
	}
	if (h->ctx->frame_size != 1024) {
		return AVERROR_BUG;
	}

	h->frame->format = AV_SAMPLE_FMT_FLTP;
	h->frame->sample_rate = sample_rate;
	h->frame->nb_samples = h->ctx->frame_size;
	if ((err = av_channel_layout_copy(&h->frame->ch_layout, &h->ctx->ch_layout)) < 0) {
		return err;
	}
	if ((err = av_frame_get_buffer(h->frame, 0)) < 0) {
		return err;
	}

	// The encoder holds one frame back. A silent frame fed here makes every
	// later frame sent return one packet at once, which callers rely on.
	av_samples_set_silence(h->frame->extended_data, 0, h->frame->nb_samples,
	                       channels, AV_SAMPLE_FMT_FLTP);
	h->frame->pts = 0;
	h->pts = h->frame->nb_samples;
	if ((err = avcodec_send_frame(h->ctx, h->frame)) < 0) {
		return err;
	}
	err = avcodec_receive_packet(h->ctx, h->pkt);
	if (err != AVERROR(EAGAIN)) {
		return err < 0 ? err : AVERROR_BUG;
	}
	return 0;
}

static int avaacenc_open(avaacenc_t* h, int sample_rate, int channels, int bitrate) {
	int err = avaacenc_init(h, sample_rate, channels, bitrate);
	if (err < 0) {
		avaacenc_close(h);
	}
	return err;
}

// Samples per channel an output frame lags its input, the prefed frame
// included.
static int avaacenc_delay(avaacenc_t* h) {
	return h->ctx->initial_padding + h->ctx->frame_size;
}

// avaacenc_encode encodes one frame of interleaved float PCM. aac_out receives
// the raw AAC payload and *out_bytes its size, 0 if the encoder returned none.
static int avaacenc_encode(avaacenc_t* h, const float* pcm,
                           uint8_t* aac_out, int aac_out_size, int* out_bytes) {
	int err;
	*out_bytes = 0;

	// Encode racing Close finds the handle already freed.
	if (!h->ctx || !h->frame || !h->pkt) {
		return AVERROR(EINVAL);
	}
	int channels = h->ctx->ch_layout.nb_channels;

	if ((err = av_frame_make_writable(h->frame)) < 0) {
		return err;
	}
	for (int c = 0; c < channels; c++) {
		float* plane = (float*)h->frame->extended_data[c];
		for (int i = 0; i < h->frame->nb_samples; i++) {
			float s = pcm[i * channels + c];
			if (s > 1.0f) {
				s = 1.0f;
			} else if (s < -1.0f) {
				s = -1.0f;
			} else if (s != s) {
				s = 0.0f; // the encoder rejects NaN
			}
			plane[i] = s;
		}
	}
	h->frame->pts = h->pts;
	h->pts += h->frame->nb_samples;

	if ((err = avcodec_send_frame(h->ctx, h->frame)) < 0) {
		return err;
	}
	err = avcodec_receive_packet(h->ctx, h->pkt);
	if (err == AVERROR(EAGAIN)) {
		return 0;
	}
	if (err < 0) {
		return err;
	}
	if (h->pkt->size > aac_out_size) {
		av_packet_unref(h->pkt);
		return AVERROR_BUFFER_TOO_SMALL;
	}
	memcpy(aac_out, h->pkt->data, h->pkt->size);
	*out_bytes = h->pkt->size;
	av_packet_unref(h->pkt);
	return 0;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/zsiec/switchframe/server/codec"
)

// aacFrameSize is the number of samples per channel in an AAC-LC frame.
const aacFrameSize = 1024

// AACEncoder wraps the libavcodec AAC encoder and implements Encoder.
// It encodes interleaved float32 PCM to ADTS-framed AAC data.
type AACEncoder struct {
	handle     C.avaacenc_t
	sampleRate int
	channels   int
	delay      int
	closed     atomic.Bool
	closeOnce  sync.Once
	outBuf     []byte // reused across Encode() calls
}

// NewAACEncoder creates a new AAC-LC encoder for the given sample rate and
// channel count, at 96kbps per channel. The native encoder reproduces loud
// steady tones poorly at lower rates (mono 1 kHz at -6 dBFS: 38 dB SNR at
// 64kbps, 69 dB at 96kbps).
func NewAACEncoder(sampleRate, channels int) (*AACEncoder, error) {
	if sampleRate <= 0 {
		return nil, fmt.Errorf("invalid sample rate: %d", sampleRate)
	}
	if channels < 1 || channels > 6 {
		return nil, fmt.Errorf("invalid channel count: %d (must be 1-6)", channels)
	}
	initAVLogLevel()

	e := &AACEncoder{
		sampleRate: sampleRate,
		channels:   channels,
		outBuf:     make([]byte, 8192),
	}
	rc := C.avaacenc_open(&e.handle, C.int(sampleRate), C.int(channels), C.int(96000*channels))
	if rc < 0 {
		return nil, fmt.Errorf("failed to open AAC encoder: code %d", int(rc))
	}
	e.delay = int(C.avaacenc_delay(&e.handle))
	return e, nil
}

// Encode encodes interleaved float32 PCM, in WAV channel order, into an
// ADTS-framed AAC frame. The input must contain exactly 1024 * channels
// samples.
func (e *AACEncoder) Encode(pcm []float32) ([]byte, error) {
	if e.closed.Load() {
		return nil, errors.New("encoder is closed")
	}

	expectedSamples := aacFrameSize * e.channels
	if len(pcm) != expectedSamples {
		return nil, fmt.Errorf("PCM must be %d samples (%d * %d channels), got %d",
			expectedSamples, aacFrameSize, e.channels, len(pcm))
	}

	var outBytes C.int
	rc := C.avaacenc_encode(
		&e.handle,
		(*C.float)(unsafe.Pointer(&pcm[0])),
		(*C.uint8_t)(unsafe.Pointer(&e.outBuf[0])),
		C.int(len(e.outBuf)),
		&outBytes,
	)
	if rc < 0 {
		return nil, fmt.Errorf("AAC encode error: code %d", int(rc))
	}

	n := int(outBytes)
	if n == 0 {
		return []byte{}, nil
	}
	// A new slice, so callers own it (outBuf is reused next call).
	out := make([]byte, 7+n)
	copy(out, codec.BuildADTS(e.sampleRate, e.channels, n))
	copy(out[7:], e.outBuf[:n])
	return out, nil
}

// Delay returns how many samples per channel the audio in an encoded frame
// lags the PCM passed in for it.
func (e *AACEncoder) Delay() int {
	return e.delay
}

// Close releases the encoder resources. Safe to call multiple times
// and concurrently from multiple goroutines.
func (e *AACEncoder) Close() error {
	e.closeOnce.Do(func() {
		e.closed.Store(true)
		C.avaacenc_close(&e.handle)
	})
	return nil
}
