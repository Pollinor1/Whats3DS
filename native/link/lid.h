#pragma once
#include <stdbool.h>
#include <stddef.h>

// Message alerts with the console closed. An application can't run while the
// console sleeps, so with alerts on Whats3DS stays awake, turns both screens
// off and keeps its connection.
void lid_load(void);
bool lid_alerts(void);
bool lid_save_alerts(bool on);

// These run on the thread that owns APT.
void lid_start(void);
void lid_poll(void);
void lid_stop(void);
void lid_suspend(void);
void lid_notify(const char *name, size_t len);

// True while the console is closed and the app is awake.
bool lid_is_closed(void);
