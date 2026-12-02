//go:build windows

#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <d3d11.h>
#include <dxgi1_2.h>
#include <mfapi.h>
#include <mfidl.h>
#include <mftransform.h>
#include <mferror.h>
#include <codecapi.h>
#include <strmif.h>

#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>

#include "windows_dxgi_mf.h"

static void set_win_err(char **err_out, const char *msg) {
    if (err_out != nullptr && msg != nullptr) {
        *err_out = _strdup(msg);
    }
}

template <typename T>
static void safe_release(T **pp) {
    if (pp && *pp) {
        (*pp)->Release();
        *pp = nullptr;
    }
}

// Convert BGRA (32-bit) to NV12 (Y plane + interleaved UV plane) for Media Foundation H.264 MFT.
static void bgra_to_nv12(const uint8_t *bgra, int stride, int width, int height, uint8_t *nv12) {
    uint8_t *y_plane = nv12;
    uint8_t *uv_plane = nv12 + (width * height);

    for (int y = 0; y < height; y++) {
        const uint8_t *row = bgra + y * stride;
        uint8_t *y_row = y_plane + y * width;
        for (int x = 0; x < width; x++) {
            int b = row[x * 4 + 0];
            int g = row[x * 4 + 1];
            int r = row[x * 4 + 2];
            int yv = ((66 * r + 129 * g + 25 * b + 128) >> 8) + 16;
            y_row[x] = (uint8_t)(yv < 0 ? 0 : (yv > 255 ? 255 : yv));
        }
    }

    for (int y = 0; y < height; y += 2) {
        const uint8_t *row0 = bgra + y * stride;
        const uint8_t *row1 = bgra + (y + 1) * stride;
        uint8_t *uv_row = uv_plane + (y / 2) * width;
        for (int x = 0; x < width; x += 2) {
            int b = (row0[x * 4 + 0] + row0[(x + 1) * 4 + 0] + row1[x * 4 + 0] + row1[(x + 1) * 4 + 0]) >> 2;
            int g = (row0[x * 4 + 1] + row0[(x + 1) * 4 + 1] + row1[x * 4 + 1] + row1[(x + 1) * 4 + 1]) >> 2;
            int r = (row0[x * 4 + 2] + row0[(x + 1) * 4 + 2] + row1[x * 4 + 2] + row1[(x + 1) * 4 + 2]) >> 2;
            int u = ((-38 * r - 74 * g + 112 * b + 128) >> 8) + 128;
            int v = ((112 * r - 94 * g - 18 * b + 128) >> 8) + 128;
            uv_row[x + 0] = (uint8_t)(u < 0 ? 0 : (u > 255 ? 255 : u));
            uv_row[x + 1] = (uint8_t)(v < 0 ? 0 : (v > 255 ? 255 : v));
        }
    }
}

struct PaneHopWinSession {
    int fps;
    int bitrate_kbps;
    int width;
    int height;
    panehop_win_frame_cb callback;
    void *user_ctx;

    volatile LONG running;
    volatile LONG force_keyframe;
    HANDLE worker;
};

static bool init_mf_h264_encoder(int width, int height, int fps, int bitrate_kbps, IMFTransform **out_mft, ICodecAPI **out_codec_api) {
    MFT_REGISTER_TYPE_INFO out_type = { MFMediaType_Video, MFVideoFormat_H264 };
    IMFActivate **activates = nullptr;
    UINT32 count = 0;

    // Prefer synchronous MFT (includes hardware-backed or MS H.264 MFT with simplest lock-step pipeline).
    HRESULT hr = MFTEnumEx(
        MFT_CATEGORY_VIDEO_ENCODER,
        MFT_ENUM_FLAG_SYNCMFT | MFT_ENUM_FLAG_LOCALMFT | MFT_ENUM_FLAG_SORTANDFILTER,
        nullptr,
        &out_type,
        &activates,
        &count
    );
    if (FAILED(hr) || count == 0) {
        return false;
    }

    IMFTransform *mft = nullptr;
    for (UINT32 i = 0; i < count; i++) {
        hr = activates[i]->ActivateObject(IID_PPV_ARGS(&mft));
        if (SUCCEEDED(hr) && mft != nullptr) {
            break;
        }
    }
    for (UINT32 i = 0; i < count; i++) {
        activates[i]->Release();
    }
    CoTaskMemFree(activates);

    if (mft == nullptr) {
        return false;
    }

    // Explicit IID_ICodecAPI ({901DB4C7-31CE-41A2-85DC-8FA0BF41B8DA}) for MinGW compatibility.
    static const GUID kIID_ICodecAPI = {
        0x901db4c7, 0x31ce, 0x41a2, {0x85, 0xdc, 0x8f, 0xa0, 0xbf, 0x41, 0xb8, 0xda}
    };
    ICodecAPI *codec_api = nullptr;
    if (SUCCEEDED(mft->QueryInterface(kIID_ICodecAPI, (void **)&codec_api))) {
        VARIANT v;
        VariantInit(&v);
        v.vt = VT_BOOL;
        v.boolVal = VARIANT_TRUE;
        codec_api->SetValue(&CODECAPI_AVLowLatencyMode, &v);

        VARIANT gop;
        VariantInit(&gop);
        gop.vt = VT_UI4;
        gop.ulVal = (ULONG)(fps * 2);
        codec_api->SetValue(&CODECAPI_AVEncMPVGOPSize, &gop);
    }

    // Configure Output Media Type (H.264 Baseline)
    IMFMediaType *out_mt = nullptr;
    MFCreateMediaType(&out_mt);
    out_mt->SetGUID(MF_MT_MAJOR_TYPE, MFMediaType_Video);
    out_mt->SetGUID(MF_MT_SUBTYPE, MFVideoFormat_H264);
    out_mt->SetUINT32(MF_MT_AVG_BITRATE, (UINT32)(bitrate_kbps * 1000));
    out_mt->SetUINT32(MF_MT_INTERLACE_MODE, MFVideoInterlace_Progressive);
    out_mt->SetUINT32(MF_MT_MPEG2_PROFILE, eAVEncH264VProfile_Base);
    MFSetAttributeSize(out_mt, MF_MT_FRAME_SIZE, (UINT32)width, (UINT32)height);
    MFSetAttributeRatio(out_mt, MF_MT_FRAME_RATE, (UINT32)fps, 1);
    MFSetAttributeRatio(out_mt, MF_MT_PIXEL_ASPECT_RATIO, 1, 1);

    hr = mft->SetOutputType(0, out_mt, 0);
    safe_release(&out_mt);
    if (FAILED(hr)) {
        safe_release(&codec_api);
        safe_release(&mft);
        return false;
    }

    // Configure Input Media Type (NV12)
    IMFMediaType *in_mt = nullptr;
    MFCreateMediaType(&in_mt);
    in_mt->SetGUID(MF_MT_MAJOR_TYPE, MFMediaType_Video);
    in_mt->SetGUID(MF_MT_SUBTYPE, MFVideoFormat_NV12);
    in_mt->SetUINT32(MF_MT_INTERLACE_MODE, MFVideoInterlace_Progressive);
    MFSetAttributeSize(in_mt, MF_MT_FRAME_SIZE, (UINT32)width, (UINT32)height);
    MFSetAttributeRatio(in_mt, MF_MT_FRAME_RATE, (UINT32)fps, 1);
    MFSetAttributeRatio(in_mt, MF_MT_PIXEL_ASPECT_RATIO, 1, 1);

    hr = mft->SetInputType(0, in_mt, 0);
    safe_release(&in_mt);
    if (FAILED(hr)) {
        safe_release(&codec_api);
        safe_release(&mft);
        return false;
    }

    mft->ProcessMessage(MFT_MESSAGE_NOTIFY_BEGIN_STREAMING, 0);
    mft->ProcessMessage(MFT_MESSAGE_NOTIFY_START_OF_STREAM, 0);

    *out_mft = mft;
    *out_codec_api = codec_api;
    return true;
}

static bool capture_gdi_bgra(int dst_w, int dst_h, uint8_t *bgra_buf) {
    HDC screen_dc = GetDC(nullptr);
    if (!screen_dc) return false;
    int src_w = GetSystemMetrics(SM_CXSCREEN);
    int src_h = GetSystemMetrics(SM_CYSCREEN);
    if (src_w <= 0 || src_h <= 0) {
        ReleaseDC(nullptr, screen_dc);
        return false;
    }

    HDC mem_dc = CreateCompatibleDC(screen_dc);
    HBITMAP bmp = CreateCompatibleBitmap(screen_dc, dst_w, dst_h);
    HGDIOBJ old = SelectObject(mem_dc, bmp);

    SetStretchBltMode(mem_dc, HALFTONE);
    StretchBlt(mem_dc, 0, 0, dst_w, dst_h, screen_dc, 0, 0, src_w, src_h, SRCCOPY | CAPTUREBLT);

    BITMAPINFO bmi;
    ZeroMemory(&bmi, sizeof(bmi));
    bmi.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
    bmi.bmiHeader.biWidth = dst_w;
    bmi.bmiHeader.biHeight = -dst_h; // top-down
    bmi.bmiHeader.biPlanes = 1;
    bmi.bmiHeader.biBitCount = 32;
    bmi.bmiHeader.biCompression = BI_RGB;

    GetDIBits(mem_dc, bmp, 0, (UINT)dst_h, bgra_buf, &bmi, DIB_RGB_COLORS);

    SelectObject(mem_dc, old);
    DeleteObject(bmp);
    DeleteDC(mem_dc);
    ReleaseDC(nullptr, screen_dc);
    return true;
}

static void win_capture_loop(PaneHopWinSession *s) {
    CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    MFStartup(MF_VERSION);

    // Try DXGI Desktop Duplication first; if unavailable (e.g. RDP/VM/lock), cleanly fall back to GDI.
    ID3D11Device *d3d_dev = nullptr;
    ID3D11DeviceContext *d3d_ctx = nullptr;
    IDXGIOutputDuplication *dupl = nullptr;
    ID3D11Texture2D *staging = nullptr;
    int dxgi_w = 0, dxgi_h = 0;

    D3D_FEATURE_LEVEL fl;
    if (SUCCEEDED(D3D11CreateDevice(nullptr, D3D_DRIVER_TYPE_HARDWARE, nullptr, 0, nullptr, 0, D3D11_SDK_VERSION, &d3d_dev, &fl, &d3d_ctx))) {
        IDXGIDevice *dxgi_dev = nullptr;
        if (SUCCEEDED(d3d_dev->QueryInterface(IID_PPV_ARGS(&dxgi_dev)))) {
            IDXGIAdapter *adapter = nullptr;
            if (SUCCEEDED(dxgi_dev->GetAdapter(&adapter))) {
                IDXGIOutput *output = nullptr;
                if (SUCCEEDED(adapter->EnumOutputs(0, &output))) {
                    IDXGIOutput1 *output1 = nullptr;
                    if (SUCCEEDED(output->QueryInterface(IID_PPV_ARGS(&output1)))) {
                        if (SUCCEEDED(output1->DuplicateOutput(d3d_dev, &dupl))) {
                            DXGI_OUTDUPL_DESC desc;
                            dupl->GetDesc(&desc);
                            dxgi_w = (int)desc.ModeDesc.Width;
                            dxgi_h = (int)desc.ModeDesc.Height;
                        }
                        safe_release(&output1);
                    }
                    safe_release(&output);
                }
                safe_release(&adapter);
            }
            safe_release(&dxgi_dev);
        }
    }

    int enc_w = s->width;
    int enc_h = s->height;
    // If DXGI matches our target dimensions (no scaling needed), use DXGI directly.
    bool use_dxgi = (dupl != nullptr && dxgi_w == enc_w && dxgi_h == enc_h);

    IMFTransform *mft = nullptr;
    ICodecAPI *codec_api = nullptr;
    if (!init_mf_h264_encoder(enc_w, enc_h, s->fps, s->bitrate_kbps, &mft, &codec_api)) {
        safe_release(&dupl);
        safe_release(&d3d_ctx);
        safe_release(&d3d_dev);
        MFShutdown();
        CoUninitialize();
        return;
    }

    const size_t bgra_size = (size_t)enc_w * (size_t)enc_h * 4;
    const size_t nv12_size = (size_t)enc_w * (size_t)enc_h * 3 / 2;
    uint8_t *bgra_buf = (uint8_t *)malloc(bgra_size);
    uint8_t *nv12_buf = (uint8_t *)malloc(nv12_size);
    if (!bgra_buf || !nv12_buf) {
        free(bgra_buf);
        free(nv12_buf);
        safe_release(&codec_api);
        safe_release(&mft);
        safe_release(&dupl);
        safe_release(&d3d_ctx);
        safe_release(&d3d_dev);
        MFShutdown();
        CoUninitialize();
        return;
    }

    const int64_t frame_dur_100ns = 10000000LL / (s->fps > 0 ? s->fps : 30);
    const int64_t frame_dur_ns = 1000000000LL / (s->fps > 0 ? s->fps : 30);
    int64_t sample_time = 0;

    while (InterlockedCompareExchange(&s->running, 1, 1) != 0) {
        ULONGLONG t0 = GetTickCount64();

        bool got_frame = false;
        if (use_dxgi && dupl != nullptr) {
            IDXGIResource *res = nullptr;
            DXGI_OUTDUPL_FRAME_INFO info;
            HRESULT hr = dupl->AcquireNextFrame(33, &info, &res);
            if (SUCCEEDED(hr) && res != nullptr) {
                ID3D11Texture2D *tex = nullptr;
                if (SUCCEEDED(res->QueryInterface(IID_PPV_ARGS(&tex)))) {
                    if (staging == nullptr) {
                        D3D11_TEXTURE2D_DESC td;
                        tex->GetDesc(&td);
                        td.Usage = D3D11_USAGE_STAGING;
                        td.BindFlags = 0;
                        td.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
                        td.MiscFlags = 0;
                        d3d_dev->CreateTexture2D(&td, nullptr, &staging);
                    }
                    if (staging != nullptr) {
                        d3d_ctx->CopyResource(staging, tex);
                        D3D11_MAPPED_SUBRESOURCE mapped;
                        if (SUCCEEDED(d3d_ctx->Map(staging, 0, D3D11_MAP_READ, 0, &mapped))) {
                            bgra_to_nv12((const uint8_t *)mapped.pData, (int)mapped.RowPitch, enc_w, enc_h, nv12_buf);
                            d3d_ctx->Unmap(staging, 0);
                            got_frame = true;
                        }
                    }
                    safe_release(&tex);
                }
                safe_release(&res);
                dupl->ReleaseFrame();
            } else if (hr == DXGI_ERROR_ACCESS_LOST) {
                use_dxgi = false;
            }
        }

        if (!got_frame) {
            if (capture_gdi_bgra(enc_w, enc_h, bgra_buf)) {
                bgra_to_nv12(bgra_buf, enc_w * 4, enc_w, enc_h, nv12_buf);
                got_frame = true;
            }
        }

        if (got_frame) {
            if (InterlockedExchange(&s->force_keyframe, 0) != 0 && codec_api != nullptr) {
                VARIANT kf;
                VariantInit(&kf);
                kf.vt = VT_UI4;
                kf.ulVal = 1;
                codec_api->SetValue(&CODECAPI_AVEncVideoForceKeyFrame, &kf);
            }

            IMFSample *in_sample = nullptr;
            IMFMediaBuffer *in_buf = nullptr;
            if (SUCCEEDED(MFCreateSample(&in_sample)) && SUCCEEDED(MFCreateMemoryBuffer((DWORD)nv12_size, &in_buf))) {
                BYTE *ptr = nullptr;
                if (SUCCEEDED(in_buf->Lock(&ptr, nullptr, nullptr))) {
                    memcpy(ptr, nv12_buf, nv12_size);
                    in_buf->Unlock();
                    in_buf->SetCurrentLength((DWORD)nv12_size);
                }
                in_sample->AddBuffer(in_buf);
                in_sample->SetSampleTime(sample_time);
                in_sample->SetSampleDuration(frame_dur_100ns);
                sample_time += frame_dur_100ns;

                mft->ProcessInput(0, in_sample, 0);
            }
            safe_release(&in_buf);
            safe_release(&in_sample);

            // Drain encoded H.264 Annex-B samples
            for (;;) {
                MFT_OUTPUT_STREAM_INFO osi;
                ZeroMemory(&osi, sizeof(osi));
                mft->GetOutputStreamInfo(0, &osi);

                MFT_OUTPUT_DATA_BUFFER odb;
                ZeroMemory(&odb, sizeof(odb));

                IMFSample *out_sample = nullptr;
                IMFMediaBuffer *out_buf = nullptr;
                bool alloc_by_us = (osi.dwFlags & (MFT_OUTPUT_STREAM_PROVIDES_SAMPLES | MFT_OUTPUT_STREAM_CAN_PROVIDE_SAMPLES)) == 0;
                if (alloc_by_us) {
                    MFCreateSample(&out_sample);
                    MFCreateMemoryBuffer(osi.cbSize > 0 ? osi.cbSize : 262144, &out_buf);
                    out_sample->AddBuffer(out_buf);
                    odb.pSample = out_sample;
                }

                DWORD status = 0;
                HRESULT hr = mft->ProcessOutput(0, 1, &odb, &status);
                if (hr == MF_E_TRANSFORM_NEED_MORE_INPUT || FAILED(hr)) {
                    safe_release(&out_buf);
                    safe_release(&out_sample);
                    if (odb.pEvents) odb.pEvents->Release();
                    break;
                }

                if (odb.pSample != nullptr) {
                    IMFMediaBuffer *contig = nullptr;
                    if (SUCCEEDED(odb.pSample->ConvertToContiguousBuffer(&contig))) {
                        BYTE *data = nullptr;
                        DWORD len = 0;
                        if (SUCCEEDED(contig->Lock(&data, nullptr, &len)) && len > 0) {
                            UINT32 clean_point = 0;
                            odb.pSample->GetUINT32(MFSampleExtension_CleanPoint, &clean_point);
                            if (s->callback) {
                                s->callback(s->user_ctx, data, (int)len, clean_point ? 1 : 0, frame_dur_ns);
                            }
                            contig->Unlock();
                        }
                        safe_release(&contig);
                    }
                    if (!alloc_by_us) {
                        odb.pSample->Release();
                    }
                }
                safe_release(&out_buf);
                safe_release(&out_sample);
                if (odb.pEvents) odb.pEvents->Release();
            }
        }

        ULONGLONG elapsed = GetTickCount64() - t0;
        ULONGLONG target = (ULONGLONG)(1000 / (s->fps > 0 ? s->fps : 30));
        if (elapsed < target) {
            Sleep((DWORD)(target - elapsed));
        }
    }

    free(bgra_buf);
    free(nv12_buf);
    safe_release(&codec_api);
    safe_release(&mft);
    safe_release(&staging);
    safe_release(&dupl);
    safe_release(&d3d_ctx);
    safe_release(&d3d_dev);
    MFShutdown();
    CoUninitialize();
}

static DWORD WINAPI win_capture_thread_proc(LPVOID param) {
    win_capture_loop((PaneHopWinSession *)param);
    return 0;
}

void *panehop_win_start(int fps, int bitrate_kbps, int max_width, int max_height, panehop_win_frame_cb cb, void *user_ctx, char **err_out) {
    if (fps <= 0) fps = 30;
    if (bitrate_kbps <= 0) bitrate_kbps = 2500;
    if (max_width <= 0) max_width = 1920;
    if (max_height <= 0) max_height = 1080;

    int w = GetSystemMetrics(SM_CXSCREEN);
    int h = GetSystemMetrics(SM_CYSCREEN);
    if (w <= 0 || h <= 0) {
        set_win_err(err_out, "unable to query primary display dimensions");
        return nullptr;
    }
    if (w > max_width || h > max_height) {
        double sw = (double)max_width / (double)w;
        double sh = (double)max_height / (double)h;
        double scale = sw < sh ? sw : sh;
        w = (int)(w * scale);
        h = (int)(h * scale);
    }
    w = (w / 2) * 2;
    h = (h / 2) * 2;
    if (w < 64) w = 640;
    if (h < 64) h = 360;

    auto *s = (PaneHopWinSession *)calloc(1, sizeof(PaneHopWinSession));
    if (!s) {
        set_win_err(err_out, "out of memory");
        return nullptr;
    }
    s->fps = fps;
    s->bitrate_kbps = bitrate_kbps;
    s->width = w;
    s->height = h;
    s->callback = cb;
    s->user_ctx = user_ctx;
    InterlockedExchange(&s->running, 1);
    InterlockedExchange(&s->force_keyframe, 1);
    s->worker = CreateThread(nullptr, 0, win_capture_thread_proc, s, 0, nullptr);
    return (void *)s;
}

void panehop_win_request_keyframe(void *handle) {
    if (!handle) return;
    auto *s = (PaneHopWinSession *)handle;
    InterlockedExchange(&s->force_keyframe, 1);
}

void panehop_win_stop(void *handle) {
    if (!handle) return;
    auto *s = (PaneHopWinSession *)handle;
    InterlockedExchange(&s->running, 0);
    if (s->worker != nullptr) {
        WaitForSingleObject(s->worker, 5000);
        CloseHandle(s->worker);
        s->worker = nullptr;
    }
    free(s);
}
