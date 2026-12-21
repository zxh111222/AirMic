#pragma once
#include <stdint.h>
#include <stdlib.h>

typedef struct AMQueue AMQueue;
typedef struct AMProbe AMProbe;
char *am_devices(void);
int am_select_input(const char *uid);
AMQueue *am_open(const char *uid, int *status);
int am_write(AMQueue *q, const int16_t *mono);
void am_close(AMQueue *q);
AMProbe *am_probe_start(const char *uid, int *status);
double am_probe_end(AMProbe *p);
int am_window(const char *url);
void am_quit(void);
void am_set_status(int state);
uint32_t am_keep_awake(void);
void am_release_awake(uint32_t identifier);
void am_error(const char *reason);
