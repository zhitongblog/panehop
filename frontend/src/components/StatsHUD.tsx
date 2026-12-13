import React, { useEffect, useState } from "react";
import type { StreamStats } from "../lib/webrtc";

export type QualityPreset = "smooth" | "balanced" | "hd";

interface Props {
  roomId: string;
  stats: StreamStats;
  privacyScreen: boolean;
  matchResolution: boolean;
  quality: QualityPreset;
  onTogglePrivacy: () => void;
  onToggleResolution: () => void;
  onCycleQuality: () => void;
  onKeyframe: () => void;
  onFullscreen: () => void;
  onDisconnect: () => void;
}

export const StatsHUD: React.FC<Props> = ({
  roomId,
  stats,
  privacyScreen,
  matchResolution,
  quality,
  onTogglePrivacy,
  onToggleResolution,
  onCycleQuality,
  onKeyframe,
  onFullscreen,
  onDisconnect,
}) => {
  const [expanded, setExpanded] = useState(true);
  const [pinned, setPinned] = useState(false);

  // Auto-collapse after 3s so the HUD never blocks the remote OS menu bar / browser tabs.
  useEffect(() => {
    const t = window.setTimeout(() => {
      setExpanded(false);
    }, 3000);
    return () => clearTimeout(t);
  }, []);

  const badgeClass =
    stats.connectionType === "P2P"
      ? "ok"
      : stats.connectionType === "TURN"
      ? "warn"
      : "";

  const isOpen = expanded || pinned;

  return (
    <div
      className={`hud-wrap ${isOpen ? "open" : "collapsed"}`}
      onMouseEnter={() => setExpanded(true)}
      onMouseLeave={() => {
        if (!pinned) setExpanded(false);
      }}
    >
      {isOpen ? (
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
          <button
            className="btn"
            style={{ padding: "4px 9px" }}
            onClick={onCycleQuality}
            title="切换画质档位（弱网/TURN中转推荐「流畅」更稳更低延迟）"
          >
            {quality === "smooth" ? "画质:流畅" : quality === "hd" ? "画质:高清" : "画质:均衡"}
          </button>
          <button
            className={`btn ${matchResolution ? "btn-primary" : ""}`}
            style={{ padding: "4px 9px" }}
            onClick={onToggleResolution}
            title="将远端分辨率切换为最接近本机屏幕比例与尺寸（断开后自动恢复）"
          >
            {matchResolution ? "适配分辨率:开" : "适配本机分辨率"}
          </button>
          <button
            className={`btn ${privacyScreen ? "btn-primary" : ""}`}
            style={{ padding: "4px 9px" }}
            onClick={onTogglePrivacy}
            title="开启/关闭远端物理屏幕黑屏防窥（不影响远控画面）"
          >
            {privacyScreen ? "隐私屏:开" : "隐私屏"}
          </button>
          <button className="btn" style={{ padding: "4px 9px" }} onClick={onKeyframe}>
            刷新画面
          </button>
          <button className="btn" style={{ padding: "4px 9px" }} onClick={onFullscreen}>
            全屏
          </button>
          <button
            className={`btn ${pinned ? "btn-primary" : ""}`}
            style={{ padding: "4px 9px" }}
            onClick={() => setPinned((p) => !p)}
            title="固定/取消固定状态条"
          >
            {pinned ? "已固定" : "固定"}
          </button>
          <button className="btn btn-danger" style={{ padding: "4px 9px" }} onClick={onDisconnect}>
            断开
          </button>
        </div>
      ) : (
        <button
          type="button"
          className="hud-tab"
          onClick={() => setExpanded(true)}
          title="展开 PaneHop 控制栏"
        >
          <span className={`hud-tab-dot ${badgeClass}`} />
          <span>{stats.rttMs} ms</span>
        </button>
      )}
    </div>
  );
};
