/* SPDX-License-Identifier: GPL-3.0-or-later */
#ifndef JFPLAY_AUDIO_SIGNAL_H
#define JFPLAY_AUDIO_SIGNAL_H
#include <stddef.h>
#include <stdint.h>
#include "audio_boost.h"
/* The audio signal check: what the decoded sound looked like on its way to
 * the core, in the ordinary log. The audio watch (audio_watch.h) says whether
 * the audio that reached the core played on time; it cannot say whether the
 * samples were right. This looks at the samples themselves, after decoding
 * and conversion to the 48 kHz stereo the core plays:
 *
 *   peak          the largest sample as decoded, and as handed to the core
 *                 (after the surround boost)
 *   full scale    samples at the 16-bit limits as decoded: clipped upstream
 *   limited       samples the surround boost's limiter reshaped
 *   steps         sample-to-sample steps of half the full range or more in a
 *                 channel, which ordinary sound does not make, and the
 *                 largest step seen
 *
 * It is a measure, not a verdict: the numbers go in the log beside the
 * format that arrived, for a report to compare with a clean playback. */

#define AUDIO_SIGNAL_STEP 32768 /* half of the 65536 range */

struct audio_signal {
    uint64_t frames;     /* stereo frames looked at */
    uint64_t full_scale; /* samples at -32768 or 32767 as decoded */
    uint64_t limited;    /* samples the boost limiter reshaped */
    uint64_t steps;      /* steps of AUDIO_SIGNAL_STEP or more */
    uint32_t peak;       /* largest magnitude as decoded */
    uint32_t peak_out;   /* largest magnitude handed to the core */
    uint32_t max_step;   /* largest step in a channel */
    int16_t last[2];
    int have_last;       /* last[] holds the frame before this block */
};

/* A seek or a new stream: the next sample does not follow the last one. */
static inline void audio_signal_break(struct audio_signal *s)
{
    s->have_last = 0;
}

static inline uint32_t audio_signal_mag(int v)
{
    return (uint32_t)(v < 0 ? -v : v);
}

/* Takes a block of decoded stereo frames; boost is the surround boost in
 * percent that will be applied to them (100 or less for none). */
static inline void audio_signal_take(struct audio_signal *s, const int16_t *in,
                                     size_t frames, int boost)
{
    for (size_t i = 0; i < frames * 2u; ++i) {
        int ch = (int)(i & 1u);
        int v = in[i];
        uint32_t mag = audio_signal_mag(v), out = mag;
        if (mag > s->peak) s->peak = mag;
        if (v == INT16_MIN || v == INT16_MAX) s->full_scale++;
        if (boost > 100) {
            if ((uint64_t)mag * (unsigned)boost > (uint64_t)AUDIO_BOOST_KNEE * 100u) s->limited++;
            out = audio_signal_mag(audio_boost_sample((int16_t)v, boost));
        }
        if (out > s->peak_out) s->peak_out = out;
        if (s->have_last) {
            uint32_t step = audio_signal_mag(v - s->last[ch]);
            if (step > s->max_step) s->max_step = step;
            if (step >= AUDIO_SIGNAL_STEP) s->steps++;
        }
        s->last[ch] = (int16_t)v;
        if (ch) s->have_last = 1;
    }
    s->frames += frames;
}
#endif
