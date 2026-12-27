#include "video/out/placebo/utils.h"
#include "utils.h"
#include "osdep/threads.h"

// For mpvk_ctx.keep_vkinst, from the first such context on.
static mp_static_mutex kept_vkinst_lock = MP_STATIC_MUTEX_INITIALIZER;
static pl_vk_inst kept_vkinst;

static pl_vk_inst create_vkinst(struct mpvk_ctx *vk, const struct pl_vk_inst_params *params)
{
    if (!vk->keep_vkinst)
        return pl_vk_inst_create(vk->pllog, params);

    mp_mutex_lock(&kept_vkinst_lock);
    if (!kept_vkinst)
        kept_vkinst = pl_vk_inst_create(vk->pllog, params);
    pl_vk_inst vkinst = kept_vkinst;
    mp_mutex_unlock(&kept_vkinst_lock);
    return vkinst;
}

bool mpvk_init(struct mpvk_ctx *vk, struct ra_ctx *ctx, const char *surface_ext)
{
    vk->pllog = mppl_log_create(ctx, ctx->vo->log);
    if (!vk->pllog)
        goto error;

    const char *exts[] = {
        VK_KHR_SURFACE_EXTENSION_NAME,
        surface_ext,
    };

    mppl_log_set_probing(vk->pllog, true);
    vk->vkinst = create_vkinst(vk, &(struct pl_vk_inst_params) {
        .debug = ctx->opts.debug,
        .debug_extra = ctx->opts.debug,
        .extensions = exts,
        .num_extensions = MP_ARRAY_SIZE(exts),
    });
    mppl_log_set_probing(vk->pllog, false);
    if (!vk->vkinst)
        goto error;

    return true;

error:
    mpvk_uninit(vk);
    return false;
}

void mpvk_uninit(struct mpvk_ctx *vk)
{
    if (vk->surface) {
        mp_assert(vk->vkinst);
        mp_assert(vk->vkinst->get_proc_addr);
        PFN_vkDestroySurfaceKHR pDestroySurfaceKHR = (PFN_vkDestroySurfaceKHR)
            vk->vkinst->get_proc_addr(vk->vkinst->instance, "vkDestroySurfaceKHR");
        if (pDestroySurfaceKHR)
            pDestroySurfaceKHR(vk->vkinst->instance, vk->surface, NULL);
        vk->surface = VK_NULL_HANDLE;
    }

    if (vk->keep_vkinst)
        vk->vkinst = NULL;
    pl_vk_inst_destroy(&vk->vkinst);
    pl_log_destroy(&vk->pllog);
}
