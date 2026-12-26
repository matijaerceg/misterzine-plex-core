#include "audio_signal.h"
#include <assert.h>
#include <stdio.h>
int main(void) {
    struct audio_signal s = {0};
    /* Quiet stereo sound: a peak, nothing at the limits, no large steps. */
    int16_t quiet[] = {100, -100, 3000, -2500, -4000, 1000, 200, 0};
    audio_signal_take(&s, quiet, 4, 100);
    assert(s.frames == 4 && s.peak == 4000 && s.peak_out == 4000);
    assert(s.full_scale == 0 && s.limited == 0 && s.steps == 0);
    assert(s.max_step == 7000); /* left: 3000 to -4000 */
    /* A step is measured inside a channel and across blocks: left goes from
       200 to -32768, right stays put. */
    int16_t jump[] = {-32768, 0, 32767, 0};
    audio_signal_take(&s, jump, 2, 100);
    assert(s.frames == 6 && s.peak == 32768 && s.full_scale == 2);
    assert(s.steps == 2 && s.max_step == 65535);
    /* After a seek the first frame follows nothing. */
    s = (struct audio_signal){0};
    int16_t a[] = {30000, 30000}, b[] = {-30000, -30000};
    audio_signal_take(&s, a, 1, 100);
    audio_signal_break(&s);
    audio_signal_take(&s, b, 1, 100);
    assert(s.steps == 0 && s.max_step == 0 && s.frames == 2);
    audio_signal_take(&s, a, 1, 100);
    assert(s.steps == 2 && s.max_step == 60000);
    /* The surround boost: a sample that stays under the limiter's knee is
       only scaled, one that passes it is counted and bent below full scale. */
    s = (struct audio_signal){0};
    int16_t soft[] = {8000, -8000}, loud[] = {12000, -20000};
    audio_signal_take(&s, soft, 1, 300);
    assert(s.limited == 0 && s.peak == 8000 && s.peak_out == 24000);
    audio_signal_take(&s, loud, 1, 300);
    assert(s.limited == 2 && s.peak == 20000);
    assert(s.peak_out > AUDIO_BOOST_KNEE && s.peak_out <= 32767);
    /* No boost: the core gets what was decoded. */
    s = (struct audio_signal){0};
    audio_signal_take(&s, loud, 1, 100);
    assert(s.limited == 0 && s.peak_out == s.peak);
    puts("audio signal ok");
    return 0;
}
