/* SPDX-License-Identifier: GPL-3.0-or-later */
#ifndef JFPLAY_AUDIO_WATCH_H
#define JFPLAY_AUDIO_WATCH_H
#include <stdint.h>
/* The audio watch: what the core's audio counters did during a playback, in
 * the ordinary log, so a report about crackling or dropouts says whether the
 * audio that reached the core played whole. The core counts the times its
 * queue ran empty while playing (AUD_UNDERRUNS), the samples it dropped as
 * late (AUD_LATE) and the samples of silence it played for a record that came
 * early (AUD_GAP). The display's late pickups and re-anchors ride along,
 * because a picture that falls behind moves the clock the audio is paced by.
 *
 * It takes the counters once a status poll. A poll where an audio counter
 * moved makes an event, logged with the movement since the last line: at
 * most one line in AUDIO_WATCH_MIN_MS and AUDIO_WATCH_MAX_LINES a playback,
 * so a stream that crackles throughout cannot fill the log. The totals keep
 * counting past the last line and go in the closing summary.
 *
 * The counters are cumulative across sessions, some saturate and some start
 * again with a stream, so only movement counts: a value below the last one
 * is taken as a counter that started again from zero. */

#define AUDIO_WATCH_MIN_MS 1000u
#define AUDIO_WATCH_MAX_LINES 40u

struct audio_counts {
    uint32_t under, late, gap;   /* the audio's: these make an event */
    uint32_t pic_late, reanchor; /* the display's: context */
    uint32_t played;             /* samples played: the summary's length */
};

struct audio_watch {
    int seen;
    struct audio_counts last, pending, total;
    uint64_t last_line_ms;
    unsigned lines;
};

static inline uint32_t audio_watch_moved(uint32_t now, uint32_t before)
{
    return now >= before ? now - before : now;
}

/* Adds one poll's movement to the pending line and the totals. */
static inline void audio_watch_take(struct audio_watch *w, const struct audio_counts *c)
{
    if (w->seen) {
#define AUDIO_WATCH_FIELD(f) do { \
        uint32_t d = audio_watch_moved(c->f, w->last.f); \
        w->pending.f += d; w->total.f += d; } while (0)
        AUDIO_WATCH_FIELD(under); AUDIO_WATCH_FIELD(late); AUDIO_WATCH_FIELD(gap);
        AUDIO_WATCH_FIELD(pic_late); AUDIO_WATCH_FIELD(reanchor); AUDIO_WATCH_FIELD(played);
#undef AUDIO_WATCH_FIELD
    }
    w->seen = 1;
    w->last = *c;
}

/* One poll's counters; returns 1 when a line is due, the movement since the
 * last line in *line. The first poll only sets the starting point. */
static inline int audio_watch_sample(struct audio_watch *w, uint64_t now_ms,
                                     const struct audio_counts *c, struct audio_counts *line)
{
    audio_watch_take(w, c);
    if (!(w->pending.under | w->pending.late | w->pending.gap)) return 0;
    if (w->lines >= AUDIO_WATCH_MAX_LINES) return 0;
    if (w->lines && now_ms - w->last_line_ms < AUDIO_WATCH_MIN_MS) return 0;
    *line = w->pending;
    w->pending = (struct audio_counts){0};
    w->last_line_ms = now_ms;
    w->lines++;
    return 1;
}
#endif
