//go:build darwin && cgo

#ifndef DESKPEER_PRESENTER_DARWIN_SHADER_H
#define DESKPEER_PRESENTER_DARWIN_SHADER_H

#include <stdint.h>
#include <string.h>

typedef struct {
	float ndcRect[4];
	float uvRect[4];
	float srcSize[2];
	float sharpen;
	int32_t isFullRange;
	int32_t isBT601;
	int32_t pad0;
	int32_t pad1;
	int32_t pad2;
} DeskPeerUniforms;

_Static_assert(sizeof(DeskPeerUniforms) == 64, "DeskPeerUniforms must match MSL 64B size");

static inline void deskpeer_fill_uniforms(
	DeskPeerUniforms *u,
	int vpW, int vpH,
	int srcW, int srcH,
	int srcX, int srcY, int srcCropW, int srcCropH,
	int dstX, int dstY, int dstW, int dstH,
	float sharpen,
	int isFullRange,
	int isBT601
) {
	memset(u, 0, sizeof(*u));
	float vw = (float)(vpW > 0 ? vpW : 1);
	float vh = (float)(vpH > 0 ? vpH : 1);
	float sw = (float)(srcW > 0 ? srcW : 1);
	float sh = (float)(srcH > 0 ? srcH : 1);

	u->ndcRect[0] = -1.0f + 2.0f * ((float)dstX / vw);
	u->ndcRect[1] =  1.0f - 2.0f * ((float)(dstY + dstH) / vh);
	u->ndcRect[2] = -1.0f + 2.0f * ((float)(dstX + dstW) / vw);
	u->ndcRect[3] =  1.0f - 2.0f * ((float)dstY / vh);

	u->uvRect[0] = (float)srcX / sw;
	u->uvRect[1] = (float)srcY / sh;
	u->uvRect[2] = (float)(srcX + srcCropW) / sw;
	u->uvRect[3] = (float)(srcY + srcCropH) / sh;

	u->srcSize[0] = sw;
	u->srcSize[1] = sh;
	u->sharpen = sharpen;
	u->isFullRange = isFullRange;
	u->isBT601 = isBT601;
}

static const char *kDeskPeerMetalShaderSource =
"#include <metal_stdlib>\n"
"using namespace metal;\n"
"\n"
"struct DeskPeerUniforms {\n"
"    float4 ndcRect;\n"
"    float4 uvRect;\n"
"    float2 srcSize;\n"
"    float sharpen;\n"
"    int isFullRange;\n"
"    int isBT601;\n"
"    int pad0;\n"
"    int pad1;\n"
"    int pad2;\n"
"};\n"
"\n"
"struct VSOut {\n"
"    float4 pos [[position]];\n"
"    float2 uv;\n"
"};\n"
"\n"
"vertex VSOut deskpeer_vs(uint vid [[vertex_id]], constant DeskPeerUniforms &u [[buffer(0)]]) {\n"
"    VSOut out;\n"
"    float2 posXY[4] = {\n"
"        float2(u.ndcRect.x, u.ndcRect.w),\n"
"        float2(u.ndcRect.z, u.ndcRect.w),\n"
"        float2(u.ndcRect.x, u.ndcRect.y),\n"
"        float2(u.ndcRect.z, u.ndcRect.y)\n"
"    };\n"
"    float2 uvXY[4] = {\n"
"        float2(u.uvRect.x, u.uvRect.y),\n"
"        float2(u.uvRect.z, u.uvRect.y),\n"
"        float2(u.uvRect.x, u.uvRect.w),\n"
"        float2(u.uvRect.z, u.uvRect.w)\n"
"    };\n"
"    out.pos = float4(posXY[vid], 0.0f, 1.0f);\n"
"    out.uv = uvXY[vid];\n"
"    return out;\n"
"}\n"
"\n"
"inline float4 catmullWeights(float t) {\n"
"    float t2 = t * t;\n"
"    float t3 = t2 * t;\n"
"    return float4(\n"
"        -0.5f * t + t2 - 0.5f * t3,\n"
"        1.0f - 2.5f * t2 + 1.5f * t3,\n"
"        0.5f * t + 2.0f * t2 - 1.5f * t3,\n"
"        -0.5f * t2 + 0.5f * t3\n"
"    );\n"
"}\n"
"\n"
"inline float3 sampleRGBClamped(texture2d<float> tex, float2 p, float2 hi) {\n"
"    uint2 coord = uint2(clamp(p, float2(0.0f), hi));\n"
"    return tex.read(coord).rgb;\n"
"}\n"
"\n"
"inline float sampleLumaClamped(texture2d<float> tex, float2 p, float2 hi) {\n"
"    uint2 coord = uint2(clamp(p, float2(0.0f), hi));\n"
"    return tex.read(coord).r;\n"
"}\n"
"\n"
"inline float3 ycbcrToRGB(float yIn, float2 uvIn, int isFullRange, int isBT601) {\n"
"    float y = yIn;\n"
"    float cb = uvIn.x - (128.0f / 255.0f);\n"
"    float cr = uvIn.y - (128.0f / 255.0f);\n"
"    if (isFullRange == 0) {\n"
"        y = (yIn - (16.0f / 255.0f)) * (255.0f / 219.0f);\n"
"        cb = cb * (255.0f / 224.0f);\n"
"        cr = cr * (255.0f / 224.0f);\n"
"    }\n"
"    y = max(y, 0.0f);\n"
"    float3 rgb;\n"
"    if (isBT601 != 0) {\n"
"        rgb.r = y + 1.402f * cr;\n"
"        rgb.g = y - 0.344136f * cb - 0.714136f * cr;\n"
"        rgb.b = y + 1.772f * cb;\n"
"    } else {\n"
"        rgb.r = y + 1.5748f * cr;\n"
"        rgb.g = y - 0.187324f * cb - 0.468124f * cr;\n"
"        rgb.b = y + 1.8556f * cb;\n"
"    }\n"
"    return clamp(rgb, 0.0f, 1.0f);\n"
"}\n"
"\n"
"fragment float4 deskpeer_fs_bgra(VSOut in [[stage_in]],\n"
"                                 texture2d<float> tex [[texture(0)]],\n"
"                                 sampler samp [[sampler(0)]],\n"
"                                 constant DeskPeerUniforms &u [[buffer(0)]]) {\n"
"    if (u.sharpen <= 0.001f || u.srcSize.x <= 1.0f || u.srcSize.y <= 1.0f) {\n"
"        return float4(tex.sample(samp, in.uv).rgb, 1.0f);\n"
"    }\n"
"    float2 hi = u.srcSize - float2(1.0f);\n"
"    float2 src = in.uv * u.srcSize - float2(0.5f);\n"
"    float2 p0 = floor(src);\n"
"    float2 f = src - p0;\n"
"    float4 wx = catmullWeights(f.x);\n"
"    float4 wy = catmullWeights(f.y);\n"
"    float3 r0 = sampleRGBClamped(tex, p0 + float2(-1, -1), hi) * wx.x +\n"
"                sampleRGBClamped(tex, p0 + float2( 0, -1), hi) * wx.y +\n"
"                sampleRGBClamped(tex, p0 + float2( 1, -1), hi) * wx.z +\n"
"                sampleRGBClamped(tex, p0 + float2( 2, -1), hi) * wx.w;\n"
"    float3 t11 = sampleRGBClamped(tex, p0 + float2(0, 0), hi);\n"
"    float3 t21 = sampleRGBClamped(tex, p0 + float2(1, 0), hi);\n"
"    float3 r1 = sampleRGBClamped(tex, p0 + float2(-1, 0), hi) * wx.x +\n"
"                t11 * wx.y + t21 * wx.z +\n"
"                sampleRGBClamped(tex, p0 + float2( 2, 0), hi) * wx.w;\n"
"    float3 t12 = sampleRGBClamped(tex, p0 + float2(0, 1), hi);\n"
"    float3 t22 = sampleRGBClamped(tex, p0 + float2(1, 1), hi);\n"
"    float3 r2 = sampleRGBClamped(tex, p0 + float2(-1, 1), hi) * wx.x +\n"
"                t12 * wx.y + t22 * wx.z +\n"
"                sampleRGBClamped(tex, p0 + float2( 2, 1), hi) * wx.w;\n"
"    float3 r3 = sampleRGBClamped(tex, p0 + float2(-1, 2), hi) * wx.x +\n"
"                sampleRGBClamped(tex, p0 + float2( 0, 2), hi) * wx.y +\n"
"                sampleRGBClamped(tex, p0 + float2( 1, 2), hi) * wx.z +\n"
"                sampleRGBClamped(tex, p0 + float2( 2, 2), hi) * wx.w;\n"
"    float3 cr = r0 * wy.x + r1 * wy.y + r2 * wy.z + r3 * wy.w;\n"
"    float3 mn = min(min(t11, t21), min(t12, t22));\n"
"    float3 mx = max(max(t11, t21), max(t12, t22));\n"
"    float3 bil = mix(mix(t11, t21, f.x), mix(t12, t22, f.x), f.y);\n"
"    float sharp = clamp(u.sharpen, 0.0f, 0.5f);\n"
"    float3 out = cr + sharp * (cr - bil);\n"
"    float3 margin = (mx - mn) * (0.08f + 0.18f * sharp);\n"
"    out = clamp(out, max(float3(0.0f), mn - margin), min(float3(1.0f), mx + margin));\n"
"    return float4(out, 1.0f);\n"
"}\n"
"\n"
"fragment float4 deskpeer_fs_biplanar(VSOut in [[stage_in]],\n"
"                                     texture2d<float> yTex [[texture(0)]],\n"
"                                     texture2d<float> uvTex [[texture(1)]],\n"
"                                     sampler samp [[sampler(0)]],\n"
"                                     constant DeskPeerUniforms &u [[buffer(0)]]) {\n"
"    float2 chroma = uvTex.sample(samp, in.uv).rg;\n"
"    if (u.sharpen <= 0.001f || u.srcSize.x <= 1.0f || u.srcSize.y <= 1.0f) {\n"
"        float y = yTex.sample(samp, in.uv).r;\n"
"        return float4(ycbcrToRGB(y, chroma, u.isFullRange, u.isBT601), 1.0f);\n"
"    }\n"
"    float2 hi = u.srcSize - float2(1.0f);\n"
"    float2 src = in.uv * u.srcSize - float2(0.5f);\n"
"    float2 p0 = floor(src);\n"
"    float2 f = src - p0;\n"
"    float4 wx = catmullWeights(f.x);\n"
"    float4 wy = catmullWeights(f.y);\n"
"    float r0 = sampleLumaClamped(yTex, p0 + float2(-1, -1), hi) * wx.x +\n"
"               sampleLumaClamped(yTex, p0 + float2( 0, -1), hi) * wx.y +\n"
"               sampleLumaClamped(yTex, p0 + float2( 1, -1), hi) * wx.z +\n"
"               sampleLumaClamped(yTex, p0 + float2( 2, -1), hi) * wx.w;\n"
"    float t11 = sampleLumaClamped(yTex, p0 + float2(0, 0), hi);\n"
"    float t21 = sampleLumaClamped(yTex, p0 + float2(1, 0), hi);\n"
"    float r1 = sampleLumaClamped(yTex, p0 + float2(-1, 0), hi) * wx.x +\n"
"               t11 * wx.y + t21 * wx.z +\n"
"               sampleLumaClamped(yTex, p0 + float2( 2, 0), hi) * wx.w;\n"
"    float t12 = sampleLumaClamped(yTex, p0 + float2(0, 1), hi);\n"
"    float t22 = sampleLumaClamped(yTex, p0 + float2(1, 1), hi);\n"
"    float r2 = sampleLumaClamped(yTex, p0 + float2(-1, 1), hi) * wx.x +\n"
"               t12 * wx.y + t22 * wx.z +\n"
"               sampleLumaClamped(yTex, p0 + float2( 2, 1), hi) * wx.w;\n"
"    float r3 = sampleLumaClamped(yTex, p0 + float2(-1, 2), hi) * wx.x +\n"
"               sampleLumaClamped(yTex, p0 + float2( 0, 2), hi) * wx.y +\n"
"               sampleLumaClamped(yTex, p0 + float2( 1, 2), hi) * wx.z +\n"
"               sampleLumaClamped(yTex, p0 + float2( 2, 2), hi) * wx.w;\n"
"    float cr = r0 * wy.x + r1 * wy.y + r2 * wy.z + r3 * wy.w;\n"
"    float mn = min(min(t11, t21), min(t12, t22));\n"
"    float mx = max(max(t11, t21), max(t12, t22));\n"
"    float bil = mix(mix(t11, t21, f.x), mix(t12, t22, f.x), f.y);\n"
"    float sharp = clamp(u.sharpen, 0.0f, 0.5f);\n"
"    float yOut = cr + sharp * (cr - bil);\n"
"    float margin = (mx - mn) * (0.08f + 0.18f * sharp);\n"
"    yOut = clamp(yOut, max(0.0f, mn - margin), min(1.0f, mx + margin));\n"
"    return float4(ycbcrToRGB(yOut, chroma, u.isFullRange, u.isBT601), 1.0f);\n"
"}\n";

#endif
