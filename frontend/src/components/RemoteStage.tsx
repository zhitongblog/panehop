import React, { useEffect, useRef, useState } from "react";
import { mapVideoCoordinates } from "../lib/input";
import type { RemoteSession, StreamStats } from "../lib/webrtc";
import { StatsHUD, type QualityPreset } from "./StatsHUD";

interface Props {
  active: boolean;
  hasTabBar?: boolean;
  roomId: string;
  label?: string;
  stream: MediaStream | null;
  session: RemoteSession;
  stats: StreamStats;
  statusText?: string;
  errorText?: string;
  onReconnect?: () => void;
  onDisconnect: () => void;
}

export const RemoteStage: React.FC<Props> = ({
  active,
  hasTabBar = false,
  roomId,
  label,
  stream,
  session,
  stats,
  statusText,
  errorText,
  onReconnect,
  onDisconnect,
}) => {
  const rootRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const lastMoveTs = useRef(0);
  const pressedCodesRef = useRef<Set<string>>(new Set());
  const [videoReady, setVideoReady] = useState(false);
  const [privacyScreen, setPrivacyScreen] = useState(false);
  const [matchResolution, setMatchResolution] = useState(false);
  const [quality, setQuality] = useState<QualityPreset>("balanced");

  useEffect(() => {
    setVideoReady(false);
    const v = videoRef.current;
    if (v && stream) {
      v.srcObject = stream;
      v.play().catch(() => {});
    }
  }, [stream]);

  useEffect(() => {
    if (!active) return;
    const v = videoRef.current;
    if (v && stream) {
      v.play().catch(() => {});
      session.requestKeyframe();
    }
  }, [active, stream, session]);

  useEffect(() => {
    if (!active || errorText) return;

    const releaseAllKeys = () => {
      if (pressedCodesRef.current.size > 0) {
        for (const code of pressedCodesRef.current) {
          session.sendControl({ t: "key_up", code });
        }
        pressedCodesRef.current.clear();
      }
      session.sendControl({ t: "release_keys" });
    };

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.isComposing || e.keyCode === 229 || !e.code) return;
      e.preventDefault();
      pressedCodesRef.current.add(e.code);
      session.sendControl({ t: "key_down", code: e.code, key: e.key });
    };
    const onKeyUp = (e: KeyboardEvent) => {
      if (!e.code) return;
      e.preventDefault();
      pressedCodesRef.current.delete(e.code);
      session.sendControl({ t: "key_up", code: e.code, key: e.key });
    };
    const onVisibilityChange = () => {
      if (document.hidden) releaseAllKeys();
    };

    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    window.addEventListener("blur", releaseAllKeys);
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("blur", releaseAllKeys);
      document.removeEventListener("visibilitychange", onVisibilityChange);
      releaseAllKeys();
    };
  }, [active, errorText, session]);

  const handleMouseMove = (e: React.MouseEvent<HTMLVideoElement>) => {
    const now = performance.now();
    if (now - lastMoveTs.current < 16) return; // cap at ~60Hz
    lastMoveTs.current = now;

    const v = videoRef.current;
    if (!v) return;
    const pt = mapVideoCoordinates(v, e.clientX, e.clientY);
    if (!pt.inside) return;
    session.sendControl({ t: "mouse_move", x: pt.x, y: pt.y });
  };

  const handleMouseDown = (e: React.MouseEvent<HTMLVideoElement>) => {
    e.preventDefault();
    const v = videoRef.current;
    if (!v) return;
    const pt = mapVideoCoordinates(v, e.clientX, e.clientY);
    if (!pt.inside) return;
    session.sendControl({ t: "mouse_down", x: pt.x, y: pt.y, b: e.button });
  };

  const handleMouseUp = (e: React.MouseEvent<HTMLVideoElement>) => {
    e.preventDefault();
    const v = videoRef.current;
    if (!v) return;
    const pt = mapVideoCoordinates(v, e.clientX, e.clientY);
    if (!pt.inside) return;
    session.sendControl({ t: "mouse_up", x: pt.x, y: pt.y, b: e.button });
  };

  const handleWheel = (e: React.WheelEvent<HTMLVideoElement>) => {
    e.preventDefault();
    session.sendControl({ t: "mouse_wheel", dx: e.deltaX, dy: e.deltaY });
  };

  const toggleFullscreen = () => {
    if (!document.fullscreenElement) {
      rootRef.current?.requestFullscreen().catch(() => {});
    } else {
      document.exitFullscreen().catch(() => {});
    }
  };

  return (
    <div
      className={`stage-root ${hasTabBar ? "with-tabs" : ""}`}
      ref={rootRef}
      style={{ display: active ? undefined : "none" }}
    >
      <StatsHUD
        roomId={label && label !== roomId ? `${label} (${roomId})` : roomId}
        stats={stats}
        privacyScreen={privacyScreen}
        matchResolution={matchResolution}
        quality={quality}
        onTogglePrivacy={() => {
          const next = !privacyScreen;
          setPrivacyScreen(next);
          session.sendControl({ t: "privacy_screen", enabled: next });
        }}
        onCycleQuality={() => {
          const order: QualityPreset[] = ["balanced", "smooth", "hd"];
          const next = order[(order.indexOf(quality) + 1) % order.length];
          setQuality(next);
          const presets: Record<QualityPreset, { bitrate_kbps: number; fps: number; w: number; h: number }> = {
            smooth: { bitrate_kbps: 1200, fps: 24, w: 1280, h: 720 },
            balanced: { bitrate_kbps: 2500, fps: 30, w: 1920, h: 1080 },
            hd: { bitrate_kbps: 5000, fps: 30, w: 2560, h: 1440 },
          };
          session.sendControl({ t: "set_quality", ...presets[next] });
        }}
        onToggleResolution={() => {
          const next = !matchResolution;
          setMatchResolution(next);
          if (next) {
            const dpr = Math.min(window.devicePixelRatio || 1, 2);
            let w = Math.round((window.screen.width || window.innerWidth) * dpr);
            let h = Math.round((window.screen.height || window.innerHeight) * dpr);
            if (w > 2560 || h > 1600) {
              const scale = Math.min(2560 / w, 1600 / h);
              w = Math.round(w * scale);
              h = Math.round(h * scale);
            }
            session.sendControl({ t: "set_resolution", w, h, restore: false });
          } else {
            session.sendControl({ t: "set_resolution", restore: true });
          }
        }}
        onKeyframe={() => session.requestKeyframe()}
        onFullscreen={toggleFullscreen}
        onDisconnect={onDisconnect}
      />
      {errorText ? (
        <div className="stage-loading stage-error">
          <div className="stage-loading-title" style={{ color: "#fca5a5" }}>
            {errorText}
          </div>
          <div className="stage-loading-sub">目标设备 {label || roomId}</div>
          <div className="row" style={{ marginTop: 10 }}>
            {onReconnect && (
              <button type="button" className="btn btn-primary" onClick={onReconnect}>
                重新连接
              </button>
            )}
            <button type="button" className="btn btn-danger" onClick={onDisconnect}>
              关闭标签页
            </button>
          </div>
        </div>
      ) : !videoReady ? (
        <div className="stage-loading">
          <div className="stage-spinner" />
          <div className="stage-loading-title">
            {statusText ||
              (stats.connectionType === "CONNECTING"
                ? "正在建立加密通道（P2P / TURN 中转）..."
                : "通道已连通，正在等待首帧画面...")}
          </div>
          <div className="stage-loading-sub">目标设备 {label || roomId}</div>
        </div>
      ) : null}
      <video
        ref={videoRef}
        className="stage-video"
        autoPlay
        playsInline
        muted
        onLoadedData={() => setVideoReady(true)}
        onPlaying={() => setVideoReady(true)}
        onContextMenu={(e) => e.preventDefault()}
        onMouseMove={handleMouseMove}
        onMouseDown={handleMouseDown}
        onMouseUp={handleMouseUp}
        onWheel={handleWheel}
      />
    </div>
  );
};
