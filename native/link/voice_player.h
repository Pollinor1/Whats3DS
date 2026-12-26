#pragma once
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

// Plays an Ogg Opus voice message while the rest of it is still decoding.
bool voice_player_start(const uint8_t *data, size_t size);
void voice_player_stop(void);
// Call often. Returns 0 at the end, or 1 plus the percentage played.
unsigned voice_player_tick(void);
// Returns 0 if nothing is loaded, 1 when playing and 2 when paused.
unsigned voice_player_toggle(void);
