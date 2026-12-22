//go:build cgo

package audio

/*
#cgo pkg-config: libavcodec libavutil
#include <libavutil/log.h>
*/
import "C"

import "sync"

// avLogOnce keeps concurrently opening codecs from racing on the FFmpeg log
// level.
var avLogOnce sync.Once

// initAVLogLevel stops libavcodec from logging every undecodable frame, which
// is already returned as an error.
func initAVLogLevel() {
	avLogOnce.Do(func() {
		C.av_log_set_level(C.AV_LOG_FATAL)
	})
}
