#ifndef PANEHOP_WINDOWS_DXGI_MF_H
#define PANEHOP_WINDOWS_DXGI_MF_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef void (*panehop_win_frame_cb)(void *user_ctx, uint8_t *data, int len, int is_keyframe, int64_t duration_ns);

void *panehop_win_start(int fps, int bitrate_kbps, int max_width, int max_height, panehop_win_frame_cb cb, void *user_ctx, char **err_out);
void panehop_win_request_keyframe(void *handle);
void panehop_win_stop(void *handle);

#ifdef __cplusplus
}
#endif

#endif
