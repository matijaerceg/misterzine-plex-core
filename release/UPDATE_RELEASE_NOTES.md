# MisterZine Plex Core 1.0.2

- Reports now also record which audio the server sends (codec, sample rate, channels) and how the decoded sound measured: its peak level, clipping, and how often the surround boost’s limiter stepped in. With the timing lines from 1.0.1, one report shows whether crackling is in the sound that arrives or comes after it.

Reuses the previous release’s qualified FPGA core with an updated app and playback worker. Settings, calibration and saved supporter access are preserved. Update through **Options > Updates**; a new install uses `MisterZine-Plex-Install-Public.sh`.

The new report lines were checked on MiSTer Pi with a test build of the playback worker.

# MisterZine Plex Core 1.0.1

- A text subtitle the app cannot fetch or read is now handed to the server to burn into the video, instead of showing nothing. If the server cannot do that either, the video plays without it and the playback screen says so for a few seconds.
- Reports now record how the audio played: whether it ran empty, came late or had gaps, and when. One report is then enough to tell where crackling or dropouts come from.

Reuses the previous release’s qualified FPGA core with an updated app and playback worker. Settings, calibration and saved supporter access are preserved. Update through **Options > Updates**; a new install uses `MisterZine-Plex-Install-Public.sh`.

Verified on MiSTer Pi with an in-app update from 1.0.0, ordinary playback and the audio lines in a report.

# MisterZine Plex Core 1.0.0

The first stable release.

- Playback is free: nothing needs a code to play, and the BETA mark is gone. A MisterZine code from Patreon unlocks the supporter extras, and a code already entered keeps working.
- New supporter screensavers under **Options > Screensaver**: **Starfield**, **Bouncing lines** and **Flying MiSTers**. Any MisterZine code unlocks them, so a card that already has the screensavers has these three too.
- **Options > Clear video calibration** puts the picture back where it was before any calibration. Pushing every edge back out in **Video calibration** does the same.
- New, in beta: saved Plex video playlists and a play queue. Turn on **Options > Show beta features** to try them.
- **Playlists** in the menu lists your saved video playlists. Play one from the top, shuffle it, or start from any title; stopping returns to the playlist with **Resume playlist** selected.
- **Add to queue** on a movie or episode page builds a lineup. **View queue** reorders, removes and starts titles, and playing something else in between returns to the title you interrupted.
- During playback, press Down on the video (twice with the controls showing) to see the queue and jump to another title.
- The queue lasts until you finish it, switch profile or server, or exit the app. Your saved Plex playlists are never changed.
- With **Show beta features** off, nothing changes.

Reuses the previous release’s qualified FPGA core with an updated app and playback worker. Settings, calibration and saved supporter access are preserved. A beta install updates to it through **Options > Updates**; a new install uses `MisterZine-Plex-Install-Public.sh`.

Verified on MiSTer Pi with playlist play, shuffle, resume and jumps, queue add, reorder, remove and clear, a server stream that ended early, and ordinary playback with the option off.

# MisterZine Plex Core 0.1.0-beta.41

Fixes a picture shifted to the left or cut off at the left edge when using MiSTer Direct Video with RetroTINK 4K Auto-Crop enabled. Open **Options > Updates** to install the new core, or use the beta installer.

# MisterZine Plex Core 0.1.0-beta.40

- ASS and SSA subtitles are now burned into the video by the server, including downloadable external tracks. This preserves styled text, karaoke, positioning and drawings instead of flattening them into plain text or showing drawing commands. Selecting these subtitles requires server video transcoding.
- Plain SRT and WebVTT subtitles continue to use the app overlay.

Reuses the previous release’s qualified FPGA core and playback worker. Settings, calibration and saved supporter access are preserved. Update through **Options > Updates**, or use the beta installer.

Verified on DE10-Nano with embedded and external styled subtitles, plain subtitles, subtitles off, pause/resume and forward/backward seeking.

# MisterZine Plex Core 0.1.0-beta.39

- Playback now checks picture timestamps before and during direct play. Files whose timing does not match the decoder switch once to a video transcode at the current position; ordinary compatible files keep direct play.
- When video encoding is required, a server response that still copies video is rejected instead of replaying the incompatible stream. Audio-only conversion can still copy compatible video.

Reuses the previous release’s qualified FPGA core. Settings, calibration and saved supporter access are preserved. Update through **Options > Updates**, or use the beta installer.

Verified on DE10-Nano with direct play, timing-triggered transcoding, pause/resume and repeated seeks.

# MisterZine Plex Core 0.1.0-beta.38

- Optional supporter chapter navigation: enable **Options > Chapters** to browse a six-thumbnail grid from the playback controls or the movie/episode page. Thumbnails appear when the server provides them. Chapters starts Off, and existing supporter codes cover it.
- Chapter browsing pauses the picture and only moves the selection. **OK** confirms the jump; **Back** cancels. Only one confirmed jump can load at a time, and Back during loading stops playback and returns to the details page.
- Video geometry calibration now gives clearer edge-by-edge instructions and keeps the square, circle and measuring guidance together on the shape step.
- Corrects a squeezed picture when a Plex video transcode resizes the image but incorrectly retains the original pixel-aspect tag. Direct play and correctly tagged transcodes keep their original aspect.
- Stopping or switching cores while video is paused now exits the playback worker promptly.
- Episodes now finish when audio continues past the last picture. The playback log also records the end-of-stream stages to help diagnose stuck endings.
- Send a report includes private network/subnet clues and the composite/S-Video setup, while omitting server names, MAC addresses and public addresses from the new network diagnostics.
- A completed Plex link-code sign-in is retained when no server answers, so Retry or restarting does not require linking again.

Reuses the previous release’s qualified FPGA core with updated app and playback worker. Settings, calibration and saved access are preserved. Update through **Options > Updates**, or use the beta installer.

# MisterZine Plex Core 0.1.0-beta.37

- A movie's edition (Director's Cut, Extended, Remastered) now shows after
  the runtime on the movie page, the Home hero and the library band, on the
  right of the playback controls, and in search results, so two editions of
  one film can be told apart.
- Composite and S-Video colour: the core now reports its video clock count
  over a whole frame to MiSTer main (words 19/20 of the current framework),
  so main computes the subcarrier exactly on every start instead of from a
  one-line measurement that landed on 80.99 or 81.01 MHz. The yc.txt lines
  added in beta.36 stay as a fallback for MiSTer releases before August 2026.
  The core also picks up the framework's Y/C chroma and NTSC timing fixes,
  registered analog audio pins and a scaler state reset at VSync.
- 720p transcodes from Plex servers that use Intel Quick Sync hardware encoding now show a picture; before, the screen stayed black while the sound played. Intel's encoder codes 720p as 1280x736 with a note to show only 720 lines, and the core silently refused anything larger than 1280x720. It now accepts pictures up to 4,096 blocks of 16x16 pixels, which its frame memory always had room for, so hardware encoding can stay on.
- If the core still decodes a stream but shows none of it, or drops its pictures as too large, the app now notices (within a second for pictures that are too large, a few seconds otherwise) and restarts the item once at the same point as a transcode of at most 854x480, instead of leaving the spinner up over the sound. A file played as stored falls back to an ordinary transcode first.
- Files coded at 1280x736 and similar sizes just over 720 lines can now play as stored, at up to 29.6 frames per second.

Ships a new qualified FPGA core. Existing settings, calibration and saved
access are preserved. Rollback restores the previous release.

# MisterZine Plex Core 0.1.0-beta.36

- Video crop set to Fill applies when playback starts again. Since the
  decoder-core release it only took effect after changing Crop under More
  during playback; a saved Video geometry calibration hid the fault.
- Theme music fades out over its last seconds instead of stopping dead.
  The clips servers hold are mostly 30 s long and cut hard at the end,
  which sounded like the app cutting the music off.
- Direct Video works again through HDMI-to-VGA adapters, such as a DAC
  feeding a 15 kHz CRT. Since the decoder-core release the core clocked the
  HDMI transmitter at 81 MHz on Direct Video and put a broadcast-style
  composite sync with equalizing pulses on the sync line; adapters dropped
  lock and the screen stayed black. The transmitter now runs at 27 MHz there
  and sends the plain composite sync the other cores use. Confirmed on the
  reporter's adapter with test build 0.1.0-beta.35.2.
- Composite and S-Video colour (MiSTer.ini vga_mode=svideo or cvbs) is now
  pinned: the installer and the app add this core's lines to the SD card's
  yc.txt, as the other cores have, so it applies from the first start. This
  fixes the occasional wrong colours after an OSD Reset or a new start, and
  the dot crawl that came with them.
- The 4:3 filter now ignores season 0 specials when judging a show, and
  re-checks the TV libraries once a day while the menus sit dimmed.

Ships a new qualified FPGA core (the Direct Video fix is in the core) with an
updated playback worker. Existing settings, calibration and saved access are
preserved. Rollback restores the previous release.
