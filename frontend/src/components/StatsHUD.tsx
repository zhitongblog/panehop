import React from "react";
import type { StreamStats } from "../lib/webrtc";

interface Props {
  roomId: string;
  stats: StreamStats;
  onKeyframe: () => void;
  onFullscreen: () => void;
  onDisconnect: () => void;
}

export const StatsHUD: React.FC<Props> = ({
  roomId,
  stats,
  onKeyframe,
  onFullscreen,
  onDisconnect,
}) => {
  const badgeClass =
    stats.connectionType === "P2P"
      ? "ok"
      : stats.connectionType === "TURN"
      ? "warn"
      : "";

  return (
    <div className="hud">
      <strong>{roomId}</strong>
      <span className={`badge ${badgeClass}`} style={{ padding: "2px 8px" }}>
        <span className="dot" />
        {stats.connectionType === "P2P"
          ? `P2P 直连 (${stats.ipVersion})`
          : stats.connectionType === "TURN"
          ? `TURN 中转 (${stats.ipVersion})`
          : "连接中"}
      </span>
      <span className="hud-metric">{stats.rttMs} ms</span>
      <span className="hud-metric">{stats.fps} fps</span>
      <span className="hud-metric">{stats.bitrateMbps} Mbps</span>
      <button className="btn" style={{ padding: "4px 9px" }} onClick={onKeyframe}>
        刷新画面
      </button>
      <button className="btn" style={{ padding: "4px 9px" }} onClick={onFullscreen}>
        全屏
      </button>
      <button className="btn btn-danger" style={{ padding: "4px 9px" }} onClick={onDisconnect}>
        断开
      </button>
    </div>
  );
};
