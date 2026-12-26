CC := arm-linux-gnueabihf-gcc
HOSTCC ?= cc
ROOT := ..
PREFIX := $(ROOT)/build/arm/ffmpeg-prefix
H264 := $(ROOT)/third_party/MiSTer_h264_decoder/hps
# the decoder project's SPS / PPS check (h264check.c), shared with its clients
H264CHECK := $(ROOT)/third_party/MiSTer_h264_decoder/clients/common

CFLAGS := -std=gnu11 -O2 -static -march=armv7-a -mfpu=neon -mfloat-abi=hard \
	-Wall -Wextra -Wpedantic -pthread -I$(PREFIX)/include -I$(H264)/include -I$(H264CHECK)
LIBS := $(ROOT)/build/arm/libh264ring.a \
	$(PREFIX)/lib/libavformat.a $(PREFIX)/lib/libavcodec.a \
	$(PREFIX)/lib/libswresample.a $(PREFIX)/lib/libavutil.a \
	$(PREFIX)/lib/libssl.a $(PREFIX)/lib/libcrypto.a \
	-lm -ldl -lpthread -latomic

.PHONY: all clean test contract-test core-owner-test audio-boost-test seek-cache-test seek-protocol-test h264-idr-test film-speed-test direct-check-test video-geometry-test packet-pacing-test vui-timing-test size-watch-test audio-watch-test audio-signal-test
all: jfplay

# Every host test: none needs the ARM toolchain or a device.
test: transcode-aspect-test video-bitrate-test menu-click-test contract-test core-owner-test audio-boost-test seek-cache-test seek-protocol-test h264-idr-test \
	film-speed-test direct-check-test video-geometry-test packet-pacing-test vui-timing-test pal-diagnostic-test size-watch-test timing-watch-test audio-watch-test audio-signal-test

jfplay: jfplay.c transcode_aspect.h video_bitrate.h menu_audio.h menu_click.h menu_tone.h audio_boost.h film_speed.h h264_idr.h seek_cache.h seek_protocol.h video_geometry.h core_owner.h \
		direct_check.h packet_pacing.h lag_watch.h timing_watch.h size_watch.h audio_watch.h audio_signal.h vui_timing.h pal_diagnostic.h $(H264CHECK)/h264check.c $(H264CHECK)/h264check.h $(ROOT)/build/arm/libh264ring.a

	$(CC) $(CFLAGS) -o $@ $< $(H264CHECK)/h264check.c $(LIBS)

direct-check-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -I$(H264CHECK) -o /tmp/jfplay-direct-check-test \
		test_direct_check.c $(H264CHECK)/h264check.c
	/tmp/jfplay-direct-check-test

.PHONY: timing-watch-test
timing-watch-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -fsanitize=address,undefined -g -o /tmp/jfplay-timing-watch-test test_timing_watch.c
	/tmp/jfplay-timing-watch-test

.PHONY: transcode-aspect-test
transcode-aspect-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-transcode-aspect-test test_transcode_aspect.c
	/tmp/jfplay-transcode-aspect-test

# Optional encoded-stream integration; requires ffmpeg/libx264 and ffprobe.
.PHONY: transcode-aspect-ffmpeg-test
transcode-aspect-ffmpeg-test:
	CC=$(HOSTCC) python3 test_transcode_aspect_ffmpeg.py

contract-test:
	python3 test_jfplay_contract.py

.PHONY: menu-click-test
menu-click-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-menu-click-test test_menu_click.c -lm
	/tmp/jfplay-menu-click-test
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-menu-audio-test test_menu_audio.c -lm
	/tmp/jfplay-menu-audio-test

core-owner-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-core-owner-test test_core_owner.c
	/tmp/jfplay-core-owner-test

audio-boost-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -o /tmp/jfplay-audio-boost-test test_audio_boost.c
	/tmp/jfplay-audio-boost-test

seek-cache-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-seek-cache-test test_seek_cache.c
	/tmp/jfplay-seek-cache-test

seek-protocol-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-seek-protocol-test test_seek_protocol.c
	/tmp/jfplay-seek-protocol-test

h264-idr-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-h264-idr-test test_h264_idr.c
	/tmp/jfplay-h264-idr-test

film-speed-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-film-speed-test test_film_speed.c
	/tmp/jfplay-film-speed-test

# It reads tools/testdata/fit_cases.txt relative to the working directory,
# so it runs from the repository root.
video-geometry-test:
	$(HOSTCC) -std=c99 -Wall -Wextra -Werror -I. -o /tmp/jfplay-video-geometry-test test_video_geometry.c
	cd $(ROOT) && /tmp/jfplay-video-geometry-test

clean:
	$(RM) jfplay

packet-pacing-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-packet-pacing-test test_packet_pacing.c
	/tmp/jfplay-packet-pacing-test

.PHONY: video-bitrate-test
video-bitrate-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-video-bitrate-test test_video_bitrate.c
	/tmp/jfplay-video-bitrate-test

vui-timing-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-vui-timing-test test_vui_timing.c
	/tmp/jfplay-vui-timing-test

size-watch-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-size-watch-test test_size_watch.c
	/tmp/jfplay-size-watch-test

audio-watch-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-audio-watch-test test_audio_watch.c
	/tmp/jfplay-audio-watch-test

audio-signal-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -O2 -o /tmp/jfplay-audio-signal-test test_audio_signal.c
	/tmp/jfplay-audio-signal-test

.PHONY: pal-diagnostic-test
pal-diagnostic-test:
	$(HOSTCC) -std=c11 -Wall -Wextra -Werror -fsanitize=address,undefined -g -o /tmp/jfplay-pal-diagnostic-test test_pal_diagnostic.c
	/tmp/jfplay-pal-diagnostic-test
