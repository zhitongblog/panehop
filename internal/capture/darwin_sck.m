//go:build darwin

#import <Foundation/Foundation.h>
#import <ScreenCaptureKit/ScreenCaptureKit.h>
#import <VideoToolbox/VideoToolbox.h>
#import <CoreMedia/CoreMedia.h>
#import <CoreVideo/CoreVideo.h>
#import <CoreGraphics/CoreGraphics.h>
#import <stdatomic.h>
#import <stdlib.h>
#import <string.h>

#include "darwin_sck.h"

@interface PaneHopCaptureSession : NSObject <SCStreamOutput, SCStreamDelegate> {
@public
    SCStream *scStream;
    VTCompressionSessionRef vtSession;
    dispatch_queue_t sampleQueue;
    panehop_frame_cb callback;
    void *userCtx;
    int targetFPS;
    int bitrateKbps;
    int width;
    int height;
    atomic_bool forceKeyframe;
    atomic_bool stopped;
}
- (void)handleEncodedSample:(CMSampleBufferRef)sampleBuffer;
@end

static void vtOutputCallback(
    void *outputCallbackRefCon,
    void *sourceFrameRefCon,
    OSStatus status,
    VTEncodeInfoFlags infoFlags,
    CMSampleBufferRef sampleBuffer
) {
    (void)sourceFrameRefCon;
    (void)infoFlags;
    if (status != noErr || sampleBuffer == NULL) {
        return;
    }
    if (!CMSampleBufferDataIsReady(sampleBuffer)) {
        return;
    }
    PaneHopCaptureSession *session = (__bridge PaneHopCaptureSession *)outputCallbackRefCon;
    if (atomic_load(&session->stopped)) {
        return;
    }
    [session handleEncodedSample:sampleBuffer];
}

@implementation PaneHopCaptureSession

- (void)handleEncodedSample:(CMSampleBufferRef)sampleBuffer {
    if (!self->callback) {
        return;
    }

    // Determine if this is a keyframe (IDR)
    BOOL isKeyframe = YES;
    CFArrayRef attachments = CMSampleBufferGetSampleAttachmentsArray(sampleBuffer, false);
    if (attachments != NULL && CFArrayGetCount(attachments) > 0) {
        CFDictionaryRef dict = CFArrayGetValueAtIndex(attachments, 0);
        if (dict != NULL && CFDictionaryContainsKey(dict, kCMSampleAttachmentKey_NotSync)) {
            CFBooleanRef notSync = CFDictionaryGetValue(dict, kCMSampleAttachmentKey_NotSync);
            if (notSync == kCFBooleanTrue) {
                isKeyframe = NO;
            }
        }
    }

    NSMutableData *annexB = [NSMutableData dataWithCapacity:65536];
    static const uint8_t startCode[4] = {0x00, 0x00, 0x00, 0x01};

    // Prepend SPS & PPS on every keyframe so browsers can decode immediately.
    if (isKeyframe) {
        CMFormatDescriptionRef formatDesc = CMSampleBufferGetFormatDescription(sampleBuffer);
        if (formatDesc != NULL) {
            size_t paramCount = 0;
            if (CMVideoFormatDescriptionGetH264ParameterSetAtIndex(formatDesc, 0, NULL, NULL, &paramCount, NULL) == noErr) {
                for (size_t i = 0; i < paramCount; i++) {
                    const uint8_t *paramPtr = NULL;
                    size_t paramLen = 0;
                    if (CMVideoFormatDescriptionGetH264ParameterSetAtIndex(formatDesc, i, &paramPtr, &paramLen, NULL, NULL) == noErr && paramPtr != NULL) {
                        [annexB appendBytes:startCode length:4];
                        [annexB appendBytes:paramPtr length:paramLen];
                    }
                }
            }
        }
    }

    // Convert AVCC length-prefixed NAL units to Annex-B start codes.
    CMBlockBufferRef blockBuf = CMSampleBufferGetDataBuffer(sampleBuffer);
    if (blockBuf == NULL) {
        return;
    }

    size_t totalLen = 0;
    char *dataPtr = NULL;
    if (CMBlockBufferGetDataPointer(blockBuf, 0, NULL, &totalLen, &dataPtr) != kCMBlockBufferNoErr || dataPtr == NULL) {
        return;
    }

    size_t offset = 0;
    while (offset + 4 <= totalLen) {
        uint32_t nalLen = 0;
        memcpy(&nalLen, dataPtr + offset, 4);
        nalLen = CFSwapInt32BigToHost(nalLen);
        offset += 4;
        if (nalLen == 0 || offset + nalLen > totalLen) {
            break;
        }
        [annexB appendBytes:startCode length:4];
        [annexB appendBytes:dataPtr + offset length:nalLen];
        offset += nalLen;
    }

    if (annexB.length > 0) {
        int64_t durationNs = (int64_t)(1000000000LL / (self->targetFPS > 0 ? self->targetFPS : 30));
        self->callback(self->userCtx, (uint8_t *)annexB.bytes, (int)annexB.length, isKeyframe ? 1 : 0, durationNs);
    }
}

- (void)stream:(SCStream *)stream didOutputSampleBuffer:(CMSampleBufferRef)sampleBuffer ofType:(SCStreamOutputType)type {
    (void)stream;
    if (type != SCStreamOutputTypeScreen || atomic_load(&self->stopped)) {
        return;
    }
    CVImageBufferRef pixelBuffer = CMSampleBufferGetImageBuffer(sampleBuffer);
    if (pixelBuffer == NULL || self->vtSession == NULL) {
        return;
    }

    CMTime pts = CMSampleBufferGetPresentationTimeStamp(sampleBuffer);
    CMTime duration = CMTimeMake(1, self->targetFPS > 0 ? self->targetFPS : 30);

    CFDictionaryRef frameProps = NULL;
    if (atomic_exchange(&self->forceKeyframe, false)) {
        const void *keys[] = { kVTEncodeFrameOptionKey_ForceKeyFrame };
        const void *vals[] = { kCFBooleanTrue };
        frameProps = CFDictionaryCreate(kCFAllocatorDefault, keys, vals, 1, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
    }

    VTCompressionSessionEncodeFrame(self->vtSession, pixelBuffer, pts, duration, frameProps, NULL, NULL);

    if (frameProps != NULL) {
        CFRelease(frameProps);
    }
}

- (void)stream:(SCStream *)stream didStopWithError:(NSError *)error {
    (void)stream;
    (void)error;
}

@end

static void set_err(char **err_out, NSString *msg) {
    if (err_out != NULL && msg != nil) {
        *err_out = strdup([msg UTF8String]);
    }
}

void *panehop_sck_start(int fps, int bitrate_kbps, int max_width, int max_height, panehop_frame_cb cb, void *user_ctx, char **err_out) {
    @autoreleasepool {
        if (fps <= 0) fps = 30;
        if (bitrate_kbps <= 0) bitrate_kbps = 4500;
        if (max_width <= 0) max_width = 2560;
        if (max_height <= 0) max_height = 1440;

        __block SCShareableContent *content = nil;
        __block NSError *contentErr = nil;
        dispatch_semaphore_t sem = dispatch_semaphore_create(0);

        [SCShareableContent getShareableContentExcludingDesktopWindows:NO
                                                  onScreenWindowsOnly:YES
                                                    completionHandler:^(SCShareableContent * _Nullable shareableContent, NSError * _Nullable error) {
            content = shareableContent;
            contentErr = error;
            dispatch_semaphore_signal(sem);
        }];

        dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC));
        if (contentErr != nil || content == nil || content.displays.count == 0) {
            set_err(err_out, contentErr ? contentErr.localizedDescription : @"No display available or Screen Recording permission denied");
            return NULL;
        }

        SCDisplay *display = content.displays.firstObject;
        // Capture native Retina pixels (2x on HiDPI displays) capped to max_width x max_height for crisp text.
        double backingScale = 1.0;
        CGDisplayModeRef mode = CGDisplayCopyDisplayMode(display.displayID);
        if (mode != NULL) {
            size_t pixW = CGDisplayModeGetPixelWidth(mode);
            size_t ptW = CGDisplayModeGetWidth(mode);
            if (ptW > 0 && pixW > ptW) {
                backingScale = (double)pixW / (double)ptW;
            }
            CGDisplayModeRelease(mode);
        }
        int w = (int)((double)display.width * backingScale);
        int h = (int)((double)display.height * backingScale);
        if (w > max_width || h > max_height) {
            double scaleW = (double)max_width / (double)w;
            double scaleH = (double)max_height / (double)h;
            double scale = scaleW < scaleH ? scaleW : scaleH;
            w = (int)(w * scale);
            h = (int)(h * scale);
        }
        // H.264 requires even dimensions.
        w = (w / 2) * 2;
        h = (h / 2) * 2;
        if (w < 64) w = 640;
        if (h < 64) h = 360;

        PaneHopCaptureSession *session = [[PaneHopCaptureSession alloc] init];
        session->callback = cb;
        session->userCtx = user_ctx;
        session->targetFPS = fps;
        session->bitrateKbps = bitrate_kbps;
        session->width = w;
        session->height = h;
        atomic_init(&session->forceKeyframe, true);
        atomic_init(&session->stopped, false);
        session->sampleQueue = dispatch_queue_create("com.panehop.sck.samples", DISPATCH_QUEUE_SERIAL);

        OSStatus vtStatus = VTCompressionSessionCreate(
            kCFAllocatorDefault,
            w,
            h,
            kCMVideoCodecType_H264,
            NULL,
            NULL,
            NULL,
            vtOutputCallback,
            (__bridge void *)session,
            &session->vtSession
        );
        if (vtStatus != noErr || session->vtSession == NULL) {
            set_err(err_out, [NSString stringWithFormat:@"VTCompressionSessionCreate failed: %d", (int)vtStatus]);
            return NULL;
        }

        VTSessionSetProperty(session->vtSession, kVTCompressionPropertyKey_RealTime, kCFBooleanTrue);
        VTSessionSetProperty(session->vtSession, kVTCompressionPropertyKey_AllowFrameReordering, kCFBooleanFalse);
        VTSessionSetProperty(session->vtSession, kVTCompressionPropertyKey_ProfileLevel, kVTProfileLevel_H264_High_AutoLevel);

        int maxKeyInterval = fps * 2;
        CFNumberRef keyIntervalNum = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &maxKeyInterval);
        VTSessionSetProperty(session->vtSession, kVTCompressionPropertyKey_MaxKeyFrameInterval, keyIntervalNum);
        CFRelease(keyIntervalNum);

        int bitRate = bitrate_kbps * 1000;
        CFNumberRef bitRateNum = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &bitRate);
        VTSessionSetProperty(session->vtSession, kVTCompressionPropertyKey_AverageBitRate, bitRateNum);
        CFRelease(bitRateNum);

        CFNumberRef fpsNum = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &fps);
        VTSessionSetProperty(session->vtSession, kVTCompressionPropertyKey_ExpectedFrameRate, fpsNum);
        CFRelease(fpsNum);

        VTCompressionSessionPrepareToEncodeFrames(session->vtSession);

        SCContentFilter *filter = [[SCContentFilter alloc] initWithDisplay:display excludingWindows:@[]];
        SCStreamConfiguration *cfg = [[SCStreamConfiguration alloc] init];
        cfg.width = (size_t)w;
        cfg.height = (size_t)h;
        cfg.minimumFrameInterval = CMTimeMake(1, fps);
        cfg.pixelFormat = kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange;
        cfg.showsCursor = YES;
        cfg.queueDepth = 3;

        session->scStream = [[SCStream alloc] initWithFilter:filter configuration:cfg delegate:session];
        NSError *addOutErr = nil;
        [session->scStream addStreamOutput:session type:SCStreamOutputTypeScreen sampleHandlerQueue:session->sampleQueue error:&addOutErr];
        if (addOutErr != nil) {
            VTCompressionSessionInvalidate(session->vtSession);
            CFRelease(session->vtSession);
            session->vtSession = NULL;
            set_err(err_out, addOutErr.localizedDescription);
            return NULL;
        }

        __block NSError *startErr = nil;
        dispatch_semaphore_t startSem = dispatch_semaphore_create(0);
        [session->scStream startCaptureWithCompletionHandler:^(NSError * _Nullable error) {
            startErr = error;
            dispatch_semaphore_signal(startSem);
        }];
        dispatch_semaphore_wait(startSem, dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC));
        if (startErr != nil) {
            VTCompressionSessionInvalidate(session->vtSession);
            CFRelease(session->vtSession);
            session->vtSession = NULL;
            set_err(err_out, startErr.localizedDescription);
            return NULL;
        }

        return (__bridge_retained void *)session;
    }
}

void panehop_sck_request_keyframe(void *handle) {
    if (handle == NULL) return;
    PaneHopCaptureSession *session = (__bridge PaneHopCaptureSession *)handle;
    atomic_store(&session->forceKeyframe, true);
}

void panehop_sck_stop(void *handle) {
    if (handle == NULL) return;
    @autoreleasepool {
        PaneHopCaptureSession *session = (__bridge_transfer PaneHopCaptureSession *)handle;
        atomic_store(&session->stopped, true);
        if (session->scStream != nil) {
            dispatch_semaphore_t sem = dispatch_semaphore_create(0);
            [session->scStream stopCaptureWithCompletionHandler:^(NSError * _Nullable error) {
                (void)error;
                dispatch_semaphore_signal(sem);
            }];
            dispatch_semaphore_wait(sem, dispatch_time(DISPATCH_TIME_NOW, 2 * NSEC_PER_SEC));
            session->scStream = nil;
        }
        if (session->vtSession != NULL) {
            VTCompressionSessionCompleteFrames(session->vtSession, kCMTimeInvalid);
            VTCompressionSessionInvalidate(session->vtSession);
            CFRelease(session->vtSession);
            session->vtSession = NULL;
        }
    }
}
