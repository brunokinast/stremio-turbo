/*
 * This file is part of mpv.
 *
 * mpv is free software; you can redistribute it and/or
 * modify it under the terms of the GNU Lesser General Public
 * License as published by the Free Software Foundation; either
 * version 2.1 of the License, or (at your option) any later version.
 *
 * mpv is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Lesser General Public License for more details.
 *
 * You should have received a copy of the GNU Lesser General Public
 * License along with mpv.  If not, see <http://www.gnu.org/licenses/>.
 */

#include <stdlib.h>
#include <time.h>

#include <libavcodec/mediacodec.h>
#include <libavutil/hwcontext.h>
#include <libavutil/hwcontext_mediacodec.h>

#include "common/common.h"
#include "osdep/timer.h"
#include "vo.h"
#include "video/mp_image.h"
#include "video/hwdec.h"

// Frames are handed to MediaCodec this long before their display time, each
// with that time attached: Android then shows it at the first vsync at or
// after it ("about two VSYNCs" ahead is what MediaCodec asks for; 100 ms is
// two refreshes at 24 Hz). Rendering immediately instead leaves the choice of
// vsync to when the release happens, so the frames' phase drifts against the
// display and its jitter makes frames collide and repeat in bursts each time
// it crosses the compositor's deadline.
#define PRESENT_AHEAD_NS MP_TIME_MS_TO_NS(100)

// MediaCodec ignores a render time further than this from now.
#define MAX_RENDER_DISTANCE_NS MP_TIME_MS_TO_NS(900)

// The core's display times follow the audio clock, which moves in steps (on
// Android, whole milliseconds), and a step near a vsync boundary can still
// move a frame to the neighbouring vsync. The times handed to MediaCodec are
// therefore smoothed as ExoPlayer smooths its release times: each one is the
// previous plus the frames' own timestamp step, corrected a little towards
// the core's time every frame (so audio and video stay locked), and reset to
// the core's time on a jump larger than MAX_SMOOTH_ERROR_NS (seeks, speed
// changes, A/V corrections).
#define MAX_SMOOTH_ERROR_NS MP_TIME_MS_TO_NS(20)
#define SMOOTH_CORRECTION 0.05
#define RATE_CORRECTION 0.005

struct priv {
    struct mp_image *next_image;
    int64_t next_pts; // display time of next_image (mp_time_ns), 0: now
    // Smoothing state: the last display time handed out, the media timestamp
    // of its frame, and the display time per media second (1/speed).
    bool smooth_valid;
    int64_t smooth_time;
    double smooth_media_pts;
    double smooth_rate;
    struct mp_hwdec_ctx hwctx;
};

// The display time to use for a frame the core wants shown at core_time.
static int64_t smooth_display_time(struct priv *p, int64_t core_time, double media_pts)
{
    if (core_time <= 0 || media_pts == MP_NOPTS_VALUE) {
        p->smooth_valid = false;
        return core_time;
    }
    double step = media_pts - p->smooth_media_pts;
    if (p->smooth_valid && step > 0 && step < 1.0) {
        int64_t predicted = p->smooth_time + (int64_t)(step * 1e9 * p->smooth_rate);
        int64_t error = core_time - predicted;
        if (llabs(error) <= MAX_SMOOTH_ERROR_NS) {
            p->smooth_time = predicted + (int64_t)(error * SMOOTH_CORRECTION);
            p->smooth_rate += RATE_CORRECTION * error / (step * 1e9);
            p->smooth_rate = MPCLAMP(p->smooth_rate, 0.2, 5.0);
            p->smooth_media_pts = media_pts;
            return p->smooth_time;
        }
    }
    p->smooth_valid = true;
    p->smooth_time = core_time;
    p->smooth_media_pts = media_pts;
    if (!(p->smooth_rate > 0))
        p->smooth_rate = 1.0;
    return core_time;
}

// The time base av_mediacodec_render_buffer_at_time() expects:
// System.nanoTime(), which is CLOCK_MONOTONIC on Android. (mp_time_ns() may
// count from CLOCK_MONOTONIC_RAW, so its values are converted by difference.)
static int64_t monotonic_ns(void)
{
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return MP_TIME_S_TO_NS(ts.tv_sec) + ts.tv_nsec;
}

static AVBufferRef *create_mediacodec_device_ref(struct vo *vo)
{
    AVBufferRef *device_ref = av_hwdevice_ctx_alloc(AV_HWDEVICE_TYPE_MEDIACODEC);
    if (!device_ref)
        return NULL;

    AVHWDeviceContext *ctx = (void *)device_ref->data;
    AVMediaCodecDeviceContext *hwctx = ctx->hwctx;
    mp_assert(vo->opts->WinID != 0 && vo->opts->WinID != -1);
    hwctx->surface = (void *)(intptr_t)(vo->opts->WinID);

    if (av_hwdevice_ctx_init(device_ref) < 0)
        av_buffer_unref(&device_ref);

    return device_ref;
}

static int preinit(struct vo *vo)
{
    struct priv *p = vo->priv;
    vo->hwdec_devs = hwdec_devices_create();
    p->hwctx = (struct mp_hwdec_ctx){
        .driver_name = "mediacodec_embed",
        .av_device_ref = create_mediacodec_device_ref(vo),
        .hw_imgfmt = IMGFMT_MEDIACODEC,
    };

    if (!p->hwctx.av_device_ref) {
        MP_VERBOSE(vo, "Failed to create hwdevice_ctx\n");
        return -1;
    }

    hwdec_devices_add(vo->hwdec_devs, &p->hwctx);
    vo_set_queue_params(vo, PRESENT_AHEAD_NS, 1, 0);
    return 0;
}

static void flip_page(struct vo *vo)
{
    struct priv *p = vo->priv;
    if (!p->next_image)
        return;

    AVMediaCodecBuffer *buffer = (AVMediaCodecBuffer *)p->next_image->planes[3];
    int64_t ahead = p->next_pts ? p->next_pts - mp_time_ns() : 0;
    if (ahead > 0 && ahead < MAX_RENDER_DISTANCE_NS) {
        av_mediacodec_render_buffer_at_time(buffer, monotonic_ns() + ahead);
    } else {
        av_mediacodec_release_buffer(buffer, 1);
    }
    mp_image_unrefp(&p->next_image);
}

static bool draw_frame(struct vo *vo, struct vo_frame *frame)
{
    struct priv *p = vo->priv;

    mp_image_t *mpi = NULL;
    if (!frame->redraw && !frame->repeat)
        mpi = mp_image_new_ref(frame->current);

    talloc_free(p->next_image);
    p->next_image = mpi;
    p->next_pts = mpi ? smooth_display_time(p, frame->pts, mpi->pts) : frame->pts;
    return VO_TRUE;
}

static int query_format(struct vo *vo, int format)
{
    return format == IMGFMT_MEDIACODEC;
}

static int control(struct vo *vo, uint32_t request, void *data)
{
    return VO_NOTIMPL;
}

static int reconfig(struct vo *vo, struct mp_image_params *params)
{
    return 0;
}

static void uninit(struct vo *vo)
{
    struct priv *p = vo->priv;
    mp_image_unrefp(&p->next_image);

    hwdec_devices_remove(vo->hwdec_devs, &p->hwctx);
    av_buffer_unref(&p->hwctx.av_device_ref);
}

const struct vo_driver video_out_mediacodec_embed = {
    .description = "Android (Embedded MediaCodec Surface)",
    .name = "mediacodec_embed",
    .caps = VO_CAP_NORETAIN,
    .preinit = preinit,
    .query_format = query_format,
    .control = control,
    .draw_frame = draw_frame,
    .flip_page = flip_page,
    .reconfig = reconfig,
    .uninit = uninit,
    .priv_size = sizeof(struct priv),
};
