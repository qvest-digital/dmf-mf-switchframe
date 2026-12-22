//go:build !cgo

package audio

import (
	"errors"
	"log/slog"
)

var errCGODisabled = errors.New("audio codec unavailable: built without cgo (install the FFmpeg libavcodec headers and enable cgo)")

func init() {
	slog.Warn("audio: built without cgo — AAC decode/encode disabled")
}

// NewAACDecoder returns an error when cgo is not available.
func NewAACDecoder(sampleRate, channels int) (Decoder, error) {
	return nil, errCGODisabled
}

// NewAACFileDecoder returns an error when cgo is not available.
func NewAACFileDecoder(sampleRate, channels int) (FileDecoder, error) {
	return nil, errCGODisabled
}

// NewAACEncoder returns an error when cgo is not available.
func NewAACEncoder(sampleRate, channels int) (Encoder, error) {
	return nil, errCGODisabled
}
