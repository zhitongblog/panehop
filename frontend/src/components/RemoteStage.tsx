import React, { useEffect, useRef, useState } from "react";
import { readLocalClipboard } from "../lib/bridge";
import { mapVideoCoordinates } from "../lib/input";
import type { RemoteSession, StreamStats } from "../lib/webrtc";
import { StatsHUD, type QualityPreset } from "./StatsHUD";

const MAC_TO_WIN_CMD_CODES = new Set([
  "KeyC",
  "KeyV",
  "KeyX",
  "KeyA",
  "KeyZ",
  "KeyY",
  "KeyS",
  "KeyF",
]);

interface Props {
  active: boolean;
  hasTabBar?: boolean;
  roomId: string;
  label?: string;
  remoteOS?: "windows" | "macos" | "linux";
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
  remoteOS = "windows",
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
  const lastSyncedClipRef = useRef("");
  const isLocalMac = /mac/i.test(navigator.platform || navigator.userAgent);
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

    const syncLocalToRemote = async (force = false) => {
      const text = await readLocalClipboard();
      if (!text) return;
      if (!force && text === lastSyncedClipRef.current) return;
      lastSyncedClipRef.current = text;
      session.sendClipboard(text);
    };

    void syncLocalToRemote(false);

    const onFocus = () => {
      void syncLocalToRemote(false);
    };

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.isComposing || e.keyCode === 229 || !e.code) return;
      e.preventDefault();

      // Mac viewer controlling Windows host: map Cmd+C/V/X/A/Z/Y/S/F -> Ctrl+...
      if (isLocalMac && remoteOS === "windows" && e.metaKey && !e.ctrlKey && MAC_TO_WIN_CMD_CODES.has(e.code)) {
        const code = e.code;
        const key = e.key;
        const sendMapped = () => {
          if (pressedCodesRef.current.has("MetaLeft")) {
            session.sendControl({ t: "key_up", code: "MetaLeft" });
            pressedCodesRef.current.delete("MetaLeft");
          }
          if (pressedCodesRef.current.has("MetaRight")) {
            session.sendControl({ t: "key_up", code: "MetaRight" });
            pressedCodesRef.current.delete("MetaRight");
          }
          session.sendControl({ t: "key_down", code: "ControlLeft", key: "Control" });
          session.sendControl({ t: "key_down", code, key });
          session.sendControl({ t: "key_up", code, key });
          session.sendControl({ t: "key_up", code: "ControlLeft", key: "Control" });
        };
        if (code === "KeyV") {
          void syncLocalToRemote(true).then(() => {
            window.setTimeout(sendMapped, 40);
          });
        } else {
          sendMapped();
        }
        return;
      }

      // Before native Ctrl+V or Cmd+V paste, push local clipboard to remote host first.
      if (e.code === "KeyV" && (e.ctrlKey || e.metaKey)) {
        const code = e.code;
        const key = e.key;
        void syncLocalToRemote(true).then(() => {
          window.setTimeout(() => {
            pressedCodesRef.current.add(code);
            session.sendControl({ t: "key_down", code, key });
          }, 40);
        });
        return;
      }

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
      if (document.hidden) {
        releaseAllKeys();
      } else {
        void syncLocalToRemote(false);
      }
    };

    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    window.addEventListener("focus", onFocus);
    window.addEventListener("blur", releaseAllKeys);
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
      window.removeEventListener("focus", onFocus);
      window.removeEventListener("blur", releaseAllKeys);
      document.removeEventListener("visibilitychange", onVisibilityChange);
      releaseAllKeys();
    };
  }, [active, errorText, session, remoteOS, isLocalMac]);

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
