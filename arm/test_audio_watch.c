#include "audio_watch.h"
#include <assert.h>
#include <stdio.h>
int main(void) {
    struct audio_watch w = {0};
    struct audio_counts line = {0};
    /* Counters left by earlier sessions are the starting point, not an event. */
    struct audio_counts c = {.under = 9, .late = 500, .gap = 0, .pic_late = 3, .reanchor = 1, .played = 12096};
    assert(!audio_watch_sample(&w, 0, &c, &line));
    /* A clean playback: only the played count moves, and nothing is logged. */
    for (int i = 1; i <= 40; i++) {
        c.played += 12000;
        assert(!audio_watch_sample(&w, (uint64_t)i * 250, &c, &line));
    }
    assert(w.lines == 0 && w.total.played == 480000 && w.total.under == 0);
    /* Pictures falling late without an audio counter moving make no line;
       they ride along in the next one. */
    c.pic_late += 4;
    assert(!audio_watch_sample(&w, 10250, &c, &line));
    c.late += 1013; c.reanchor += 1;
    assert(audio_watch_sample(&w, 10500, &c, &line));
    assert(line.late == 1013 && line.under == 0 && line.gap == 0);
    assert(line.pic_late == 4 && line.reanchor == 1);
    /* A burst: movement inside the same second waits, then goes out whole. */
    c.under += 2; c.late += 100;
    assert(!audio_watch_sample(&w, 10750, &c, &line));
    c.under += 3;
    assert(!audio_watch_sample(&w, 11000, &c, &line));
    assert(!audio_watch_sample(&w, 11250, &c, &line));
    assert(audio_watch_sample(&w, 11500, &c, &line));
    assert(line.under == 5 && line.late == 100 && line.pic_late == 0);
    assert(w.lines == 2 && w.total.under == 5 && w.total.late == 1113);
    /* A counter that starts again with a stream counts from zero. */
    c.late = 40;
    assert(audio_watch_sample(&w, 20000, &c, &line));
    assert(line.late == 40 && w.total.late == 1153);
    /* A stream that crackles throughout: the lines stop at the cap, the
       totals keep counting. */
    w = (struct audio_watch){0};
    c = (struct audio_counts){0};
    assert(!audio_watch_sample(&w, 0, &c, &line));
    unsigned lines = 0;
    for (unsigned i = 1; i <= 400; i++) {
        c.under += 1; c.gap += 48;
        lines += (unsigned)audio_watch_sample(&w, (uint64_t)i * 1000, &c, &line);
    }
    assert(lines == AUDIO_WATCH_MAX_LINES && w.lines == AUDIO_WATCH_MAX_LINES);
    assert(w.total.under == 400 && w.total.gap == 400 * 48);
    /* The closing poll only adds to the totals. */
    c.under += 1;
    audio_watch_take(&w, &c);
    assert(w.total.under == 401 && w.lines == AUDIO_WATCH_MAX_LINES);
    puts("audio watch checks passed");
}
