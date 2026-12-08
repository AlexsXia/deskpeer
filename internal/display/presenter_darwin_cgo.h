//go:build darwin && cgo

#ifndef DESKPEER_PRESENTER_DARWIN_CGO_H
#define DESKPEER_PRESENTER_DARWIN_CGO_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

int deskpeer_display_has_avsamplebuffer_layer(void);

void *deskpeer_display_create(uintptr_t nativeHandle, int w, int h, int vrr, int *errCode);

int deskpeer_display_set_viewport(void *handle, int x, int y, int w, int h);
void deskpeer_display_set_visible(void *handle, int visible);

int deskpeer_display_present_cvpixelbuffer(
	void *handle,
	uintptr_t pbHandle,
	int srcX, int srcY, int srcCropW, int srcCropH,
	int dstX, int dstY, int dstW, int dstH,
	float sharpen
);

int deskpeer_display_present_bgra(
	void *handle,
	const uint8_t *pixels,
	int stride,
	int srcW, int srcH,
	int srcX, int srcY, int srcCropW, int srcCropH,
	int dstX, int dstY, int dstW, int dstH,
	float sharpen
);

void deskpeer_display_destroy(void *handle);

#ifdef __cplusplus
}
#endif

#endif
