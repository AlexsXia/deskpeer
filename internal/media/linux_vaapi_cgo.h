//go:build linux && cgo

#ifndef DESKPEER_LINUX_VAAPI_CGO_H
#define DESKPEER_LINUX_VAAPI_CGO_H

#include <dlfcn.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

typedef void *VADisplay;
typedef int VAStatus;
typedef unsigned int VAGenericID;
typedef VAGenericID VAConfigID;
typedef VAGenericID VAContextID;
typedef VAGenericID VASurfaceID;
typedef VAGenericID VABufferID;

enum {
	DP_VA_STATUS_SUCCESS       = 0,
	DP_VA_RT_FORMAT_YUV420     = 0x00000001,
	DP_VA_RT_FORMAT_YUV444     = 0x00000004,
	DP_VA_PROFILE_H264_HIGH    = 7,
	DP_VA_PROFILE_HEVC_MAIN    = 17,
	DP_VA_PROFILE_AV1_PROFILE0 = 32,
	DP_VA_ENTRYPOINT_VLD       = 1,
	DP_VA_ENTRYPOINT_ENCSLICE  = 6,
	DP_VA_BUF_PIC_PARAM        = 0,
	DP_VA_BUF_SLICE_DATA       = 4,
	DP_VA_BUF_ENC_CODED        = 21,
	DP_VA_BUF_ENC_SEQ          = 22,
	DP_VA_BUF_ENC_PICTURE      = 23,
	DP_VA_BUF_ENC_SLICE        = 24,
	DP_VA_BUF_ENC_MISC         = 27,
	DP_VA_MISC_RATE_CONTROL    = 1,
	DP_VA_MISC_RIR             = 11,
	DP_VA_ATTRIB_MEM_TYPE      = 1,
	DP_VA_ATTRIB_EXT_BUF       = 2,
	DP_VA_MEM_TYPE_DRM_PRIME   = 0x40000000,
	DP_VA_MEM_TYPE_DRM_PRIME_2 = 0x20000000,
	DP_VA_FOURCC_NV12          = 0x3231564E,
	DP_VA_FOURCC_AYUV          = 0x56555941
};

typedef struct {
	int type;
	unsigned int flags;
	struct {
		int type;
		union {
			int i;
			void *p;
		} value;
	} value;
} DPVASurfaceAttrib;

typedef struct {
	uint32_t pixel_format;
	uint32_t width;
	uint32_t height;
	uint32_t data_size;
	uint32_t num_planes;
	uint32_t pitches[4];
	uint32_t offsets[4];
	uintptr_t *buffers;
	uint32_t num_buffers;
	uint32_t flags;
	void *private_data;
} DPVASurfaceAttribExternalBuffers;

typedef struct {
	uint32_t bits_per_second;
	uint32_t target_percentage;
	uint32_t window_size;
	uint32_t initial_qp;
	uint32_t min_qp;
	uint32_t basic_unit_size;
	uint32_t rc_flags;
} DPVAEncMiscRC;

typedef struct {
	uint32_t rir_flags;
	uint32_t intra_insertion_size;
	uint32_t intra_insert_location;
	uint32_t qp_delta_for_inserted_intra;
} DPVAEncMiscRIR;

typedef struct {
	uint32_t size;
	uint32_t bit_offset;
	uint32_t status;
	uint32_t reserved;
	void *buf;
	void *next;
} DPVACodedBufferSegment;

typedef struct {
	int drm_fd;
	void *libva;
	void *libva_drm;
	VADisplay dpy;
	VAConfigID cfg_id;
	VAContextID ctx_id;
	VASurfaceID surface_id;
	VABufferID coded_buf;
	int width;
	int height;
	int fourcc;
	int profile;
	int entrypoint;
	VADisplay (*vaGetDisplayDRM)(int);
	VAStatus (*vaInitialize)(VADisplay, int *, int *);
	VAStatus (*vaTerminate)(VADisplay);
	int (*vaMaxNumEntrypoints)(VADisplay);
	VAStatus (*vaQueryConfigEntrypoints)(VADisplay, int, int *, int *);
	VAStatus (*vaCreateConfig)(VADisplay, int, int, void *, int, VAConfigID *);
	VAStatus (*vaDestroyConfig)(VADisplay, VAConfigID);
	VAStatus (*vaCreateContext)(VADisplay, VAConfigID, int, int, int, VASurfaceID *, int, VAContextID *);
	VAStatus (*vaDestroyContext)(VADisplay, VAContextID);
	VAStatus (*vaCreateSurfaces)(VADisplay, unsigned int, unsigned int, unsigned int, VASurfaceID *, unsigned int, DPVASurfaceAttrib *, unsigned int);
	VAStatus (*vaDestroySurfaces)(VADisplay, VASurfaceID *, int);
	VAStatus (*vaCreateBuffer)(VADisplay, VAContextID, int, unsigned int, unsigned int, void *, VABufferID *);
	VAStatus (*vaDestroyBuffer)(VADisplay, VABufferID);
	VAStatus (*vaBeginPicture)(VADisplay, VAContextID, VASurfaceID);
	VAStatus (*vaRenderPicture)(VADisplay, VAContextID, VABufferID *, int);
	VAStatus (*vaEndPicture)(VADisplay, VAContextID);
	VAStatus (*vaSyncSurface)(VADisplay, VASurfaceID);
	VAStatus (*vaMapBuffer)(VADisplay, VABufferID, void **);
	VAStatus (*vaUnmapBuffer)(VADisplay, VABufferID);
	VAStatus (*vaExportSurfaceHandle)(VADisplay, VASurfaceID, uint32_t, uint32_t, void *);
} DPVACtx;

static inline void dp_va_close(DPVACtx *c);

static inline int dp_va_open(DPVACtx *c, int profile, int entrypoint, int width, int height, int chroma444) {
	if (!c) return -1;
	memset(c, 0, sizeof(*c));
	c->drm_fd = -1;
	c->libva = dlopen("libva.so.2", RTLD_LAZY | RTLD_LOCAL);
	c->libva_drm = dlopen("libva-drm.so.2", RTLD_LAZY | RTLD_LOCAL);
	if (!c->libva || !c->libva_drm) goto fail;

	c->vaGetDisplayDRM = dlsym(c->libva_drm, "vaGetDisplayDRM");
	c->vaInitialize = dlsym(c->libva, "vaInitialize");
	c->vaTerminate = dlsym(c->libva, "vaTerminate");
	c->vaMaxNumEntrypoints = dlsym(c->libva, "vaMaxNumEntrypoints");
	c->vaQueryConfigEntrypoints = dlsym(c->libva, "vaQueryConfigEntrypoints");
	c->vaCreateConfig = dlsym(c->libva, "vaCreateConfig");
	c->vaDestroyConfig = dlsym(c->libva, "vaDestroyConfig");
	c->vaCreateContext = dlsym(c->libva, "vaCreateContext");
	c->vaDestroyContext = dlsym(c->libva, "vaDestroyContext");
	c->vaCreateSurfaces = dlsym(c->libva, "vaCreateSurfaces");
	c->vaDestroySurfaces = dlsym(c->libva, "vaDestroySurfaces");
	c->vaCreateBuffer = dlsym(c->libva, "vaCreateBuffer");
	c->vaDestroyBuffer = dlsym(c->libva, "vaDestroyBuffer");
	c->vaBeginPicture = dlsym(c->libva, "vaBeginPicture");
	c->vaRenderPicture = dlsym(c->libva, "vaRenderPicture");
	c->vaEndPicture = dlsym(c->libva, "vaEndPicture");
	c->vaSyncSurface = dlsym(c->libva, "vaSyncSurface");
	c->vaMapBuffer = dlsym(c->libva, "vaMapBuffer");
	c->vaUnmapBuffer = dlsym(c->libva, "vaUnmapBuffer");
	c->vaExportSurfaceHandle = dlsym(c->libva, "vaExportSurfaceHandle");
	if (!c->vaGetDisplayDRM || !c->vaInitialize || !c->vaTerminate || !c->vaMaxNumEntrypoints || !c->vaQueryConfigEntrypoints || !c->vaCreateConfig || !c->vaCreateSurfaces || !c->vaCreateContext) goto fail;

	for (int i = 128; i < 136; i++) {
		char path[32];
		snprintf(path, sizeof(path), "/dev/dri/renderD%d", i);
		int fd = open(path, O_RDWR | O_CLOEXEC);
		if (fd < 0) continue;
		VADisplay dpy = c->vaGetDisplayDRM(fd);
		if (!dpy) {
			close(fd);
			continue;
		}
		int maj = 0, min = 0;
		if (c->vaInitialize(dpy, &maj, &min) != DP_VA_STATUS_SUCCESS) {
			c->vaTerminate(dpy);
			close(fd);
			continue;
		}
		int max_eps = c->vaMaxNumEntrypoints(dpy);
		int found = 0;
		if (max_eps > 0 && max_eps <= 4096) {
			int *eps = (int *)calloc((size_t)max_eps, sizeof(int));
			if (eps) {
				int ep_count = 0;
				if (c->vaQueryConfigEntrypoints(dpy, profile, eps, &ep_count) == DP_VA_STATUS_SUCCESS) {
					if (ep_count > max_eps) ep_count = max_eps;
					for (int j = 0; j < ep_count; j++) {
						if (eps[j] == entrypoint) { found = 1; break; }
					}
				}
				free(eps);
			}
		}
		if (found) {
			c->drm_fd = fd;
			c->dpy = dpy;
			break;
		}
		c->vaTerminate(dpy);
		close(fd);
	}
	if (!c->dpy) goto fail;

	if (c->vaCreateConfig(c->dpy, profile, entrypoint, NULL, 0, &c->cfg_id) != DP_VA_STATUS_SUCCESS) goto fail;
	unsigned int rt_fmt = chroma444 ? DP_VA_RT_FORMAT_YUV444 : DP_VA_RT_FORMAT_YUV420;
	int w = width > 0 ? width : 1920;
	int h = height > 0 ? height : 1080;
	if (c->vaCreateSurfaces(c->dpy, rt_fmt, (unsigned int)w, (unsigned int)h, &c->surface_id, 1, NULL, 0) != DP_VA_STATUS_SUCCESS) goto fail;
	if (c->vaCreateContext(c->dpy, c->cfg_id, w, h, 1, &c->surface_id, 1, &c->ctx_id) != DP_VA_STATUS_SUCCESS) goto fail;
	if (entrypoint == DP_VA_ENTRYPOINT_ENCSLICE && c->vaCreateBuffer) {
		c->vaCreateBuffer(c->dpy, c->ctx_id, DP_VA_BUF_ENC_CODED, (unsigned int)(w * h * 2), 1, NULL, &c->coded_buf);
	}
	c->width = w;
	c->height = h;
	c->fourcc = chroma444 ? DP_VA_FOURCC_AYUV : DP_VA_FOURCC_NV12;
	c->profile = profile;
	c->entrypoint = entrypoint;
	return 0;

fail:
	dp_va_close(c);
	return -1;
}

static inline int dp_va_import_dmabuf(DPVACtx *c, uintptr_t dmabuf_fd, VASurfaceID *surf_out) {
	if (!c || !c->dpy || !c->vaCreateSurfaces || dmabuf_fd == 0) return -1;
	DPVASurfaceAttribExternalBuffers ext;
	memset(&ext, 0, sizeof(ext));
	uintptr_t buf_handle = dmabuf_fd;
	ext.pixel_format = (uint32_t)c->fourcc;
	ext.width = (uint32_t)c->width;
	ext.height = (uint32_t)c->height;
	ext.num_planes = (c->fourcc == DP_VA_FOURCC_AYUV) ? 1 : 2;
	ext.pitches[0] = (uint32_t)((c->fourcc == DP_VA_FOURCC_AYUV) ? c->width * 4 : c->width);
	ext.pitches[1] = (uint32_t)c->width;
	ext.buffers = &buf_handle;
	ext.num_buffers = 1;

	DPVASurfaceAttrib attribs[2];
	memset(attribs, 0, sizeof(attribs));
	attribs[0].type = DP_VA_ATTRIB_MEM_TYPE;
	attribs[0].flags = 1;
	attribs[0].value.type = 1;
	attribs[0].value.value.i = DP_VA_MEM_TYPE_DRM_PRIME;
	attribs[1].type = DP_VA_ATTRIB_EXT_BUF;
	attribs[1].flags = 1;
	attribs[1].value.type = 3; // VAGenericValueTypePointer
	attribs[1].value.value.p = &ext;

	unsigned int rt_fmt = (c->fourcc == DP_VA_FOURCC_AYUV) ? DP_VA_RT_FORMAT_YUV444 : DP_VA_RT_FORMAT_YUV420;
	return c->vaCreateSurfaces(c->dpy, rt_fmt, (unsigned int)c->width, (unsigned int)c->height, surf_out, 1, attribs, 2);
}

static inline void dp_va_destroy_surface(DPVACtx *c, VASurfaceID surf) {
	if (c && c->dpy && c->vaDestroySurfaces && surf != 0) {
		c->vaDestroySurfaces(c->dpy, &surf, 1);
	}
}

static inline int dp_va_submit_misc(DPVACtx *c, int misc_type, uint32_t v1, uint32_t v2) {
	if (!c || !c->dpy || !c->vaCreateBuffer || !c->vaRenderPicture) return -1;
	struct {
		int type;
		union {
			DPVAEncMiscRC rc;
			DPVAEncMiscRIR rir;
		} data;
	} param;
	memset(&param, 0, sizeof(param));
	param.type = misc_type;
	if (misc_type == DP_VA_MISC_RATE_CONTROL) {
		param.data.rc.bits_per_second = v1;
		param.data.rc.target_percentage = 95;
		param.data.rc.window_size = 500;
	} else if (misc_type == DP_VA_MISC_RIR) {
		param.data.rir.rir_flags = v1 > 0 ? 1 : 0;
		param.data.rir.intra_insertion_size = v2;
	}
	VABufferID bid = 0;
	if (c->vaCreateBuffer(c->dpy, c->ctx_id, DP_VA_BUF_ENC_MISC, sizeof(param), 1, &param, &bid) != DP_VA_STATUS_SUCCESS) {
		return -1;
	}
	VAStatus st = c->vaRenderPicture(c->dpy, c->ctx_id, &bid, 1);
	if (c->vaDestroyBuffer) c->vaDestroyBuffer(c->dpy, bid);
	return st == DP_VA_STATUS_SUCCESS ? 0 : -1;
}

static inline int dp_va_encode_surface(DPVACtx *c, VASurfaceID surf, int forceIDR, uint8_t **outBuf, size_t *outLen) {
	if (!c || !c->dpy || !c->coded_buf || !c->vaBeginPicture || !c->vaEndPicture || !c->vaSyncSurface || !c->vaMapBuffer || !c->vaUnmapBuffer) {
		return -1;
	}
	(void)forceIDR;
	if (c->vaBeginPicture(c->dpy, c->ctx_id, surf) != DP_VA_STATUS_SUCCESS) return -2;
	if (c->vaEndPicture(c->dpy, c->ctx_id) != DP_VA_STATUS_SUCCESS) return -3;
	if (c->vaSyncSurface(c->dpy, surf) != DP_VA_STATUS_SUCCESS) return -4;
	void *mapped = NULL;
	if (c->vaMapBuffer(c->dpy, c->coded_buf, &mapped) != DP_VA_STATUS_SUCCESS || !mapped) return -5;
	DPVACodedBufferSegment *seg = (DPVACodedBufferSegment *)mapped;
	size_t total = 0;
	for (DPVACodedBufferSegment *cur = seg; cur != NULL; cur = (DPVACodedBufferSegment *)cur->next) {
		total += cur->size;
	}
	uint8_t *buf = total > 0 ? (uint8_t *)malloc(total) : NULL;
	size_t off = 0;
	if (buf) {
		for (DPVACodedBufferSegment *cur = seg; cur != NULL; cur = (DPVACodedBufferSegment *)cur->next) {
			if (cur->buf && cur->size > 0) {
				memcpy(buf + off, cur->buf, cur->size);
				off += cur->size;
			}
		}
	}
	c->vaUnmapBuffer(c->dpy, c->coded_buf);
	*outBuf = buf;
	*outLen = off;
	return 0;
}

static inline void dp_va_close(DPVACtx *c) {
	if (!c) return;
	if (c->dpy) {
		if (c->coded_buf && c->vaDestroyBuffer) c->vaDestroyBuffer(c->dpy, c->coded_buf);
		if (c->ctx_id && c->vaDestroyContext) c->vaDestroyContext(c->dpy, c->ctx_id);
		if (c->surface_id && c->vaDestroySurfaces) c->vaDestroySurfaces(c->dpy, &c->surface_id, 1);
		if (c->cfg_id && c->vaDestroyConfig) c->vaDestroyConfig(c->dpy, c->cfg_id);
		if (c->vaTerminate) c->vaTerminate(c->dpy);
	}
	if (c->drm_fd >= 0) close(c->drm_fd);
	if (c->libva_drm) dlclose(c->libva_drm);
	if (c->libva) dlclose(c->libva);
	memset(c, 0, sizeof(*c));
	c->drm_fd = -1;
}

#endif
