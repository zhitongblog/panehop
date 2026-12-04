import React, { useEffect, useRef, useState } from "react";
import { mapVideoCoordinates } from "../lib/input";
import type { RemoteSession, StreamStats } from "../lib/webrtc";
import { StatsHUD } from "./StatsHUD";

interface Props {
  roomId: string;
  stream: MediaStream | null;
  session: RemoteSession;
  stats: StreamStats;
  onDisconnect: () => void;
}

export const RemoteStage: React.FC<Props> = ({
  roomId,
  stream,
  session,
  stats,
  onDisconnect,
}) => {
  const rootRef = useRef<HTMLDivElement>(null);
  const videoRef = useRef<HTMLVideoElement>(null);
  const lastMoveTs = useRef(0);
  const [videoReady, setVideoReady] = useState(false);
  const [privacyScreen, setPrivacyScreen] = useState(false);

  useEffect(() => {
    setVideoReady(false);
    const v = videoRef.current;
    if (v && stream) {
      v.srcObject = stream;
      v.play().catch(() => {});
    }
  }, [stream]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      e.preventDefault();
      session.sendControl({ t: "key_down", code: e.code, key: e.key });
    };
    const onKeyUp = (e: KeyboardEvent) => {
      e.preventDefault();
      session.sendControl({ t: "key_up", code: e.code, key: e.key });
    };

    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
    };
  }, [session]);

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
    <div className="stage-root" ref={rootRef}>
      <StatsHUD
        roomId={roomId}
        stats={stats}
        privacyScreen={privacyScreen}
        onTogglePrivacy={() => {
          const next = !privacyScreen;
          setPrivacyScreen(next);
          session.sendControl({ t: "privacy_screen", enabled: next });
        }}
        onKeyframe={() => session.requestKeyframe()}
        onFullscreen={toggleFullscreen}
        onDisconnect={onDisconnect}
      />
      {!videoReady && (
        <div className="stage-loading">
          <div className="stage-spinner" />
          <div className="stage-loading-title">
            {stats.connectionType === "CONNECTING"
              ? "正在建立加密通道（P2P / TURN 中转）..."
              : "通道已连通，正在等待首帧画面..."}
          </div>
          <div className="stage-loading-sub">目标设备 {roomId}</div>
        </div>
      )}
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
