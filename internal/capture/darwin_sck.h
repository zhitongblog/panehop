#ifndef PANEHOP_DARWIN_SCK_H
#define PANEHOP_DARWIN_SCK_H

#include <stdint.h>

typedef void (*panehop_frame_cb)(void *user_ctx, uint8_t *data, int len, int is_keyframe, int64_t duration_ns);

void *panehop_sck_start(int fps, int bitrate_kbps, int max_width, int max_height, panehop_frame_cb cb, void *user_ctx, char **err_out);
void panehop_sck_request_keyframe(void *handle);
void panehop_sck_stop(void *handle);

#endif
