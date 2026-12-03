import React, { useMemo, useState } from "react";
import type { RecentPeer } from "../lib/bridge";
import { formatRoomId, normalizeRoomId } from "../lib/webrtc";

interface Props {
  peers: RecentPeer[];
  onlineMap: Record<string, boolean>;
  connecting: boolean;
  refreshingPresence: boolean;
  onRefreshPresence: () => void;
  onQuickConnect: (peer: RecentPeer) => void;
  onOpenManualConnect?: () => void;
  onSavePeer: (peer: {
    roomId: string;
    name: string;
    os: "windows" | "macos" | "linux";
    group: string;
    pin: string;
  }) => void;
  onTogglePin: (roomId: string) => void;
  onRemovePeer: (roomId: string) => void;
}

function formatRelativeTime(ts?: number): string {
  if (!ts) return "尚未连接";
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return "刚刚";
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时前`;
  return `${Math.floor(diffSec / 86400)} 天前`;
}

function osLabel(os?: string): string {
  if (os === "macos") return "Mac";
  if (os === "linux") return "Linux";
  return "Win";
}

export const DeviceListCard: React.FC<Props> = ({
  peers,
  onlineMap,
  connecting,
  refreshingPresence,
  onRefreshPresence,
  onQuickConnect,
  onOpenManualConnect,
  onSavePeer,
  onTogglePin,
  onRemovePeer,
}) => {
  const [query, setQuery] = useState("");
  const [activeFilter, setActiveFilter] = useState<string>("__all__");
  const [editing, setEditing] = useState<{
    roomId: string;
    name: string;
    os: "windows" | "macos" | "linux";
    group: string;
    pin: string;
  } | null>(null);

  const groups = useMemo(() => {
    const set = new Set<string>();
    peers.forEach((p) => {
      if (p.group?.trim()) set.add(p.group.trim());
    });
    return Array.from(set);
  }, [peers]);

  const onlineCount = useMemo(
    () => peers.filter((p) => onlineMap[normalizeRoomId(p.room_id)]).length,
    [peers, onlineMap]
  );

  const filteredPeers = useMemo(() => {
    const q = query.trim().toLowerCase();
    return [...peers]
      .filter((p) => {
        const norm = normalizeRoomId(p.room_id);
        const isOnline = Boolean(onlineMap[norm]);
        if (activeFilter === "__online__" && !isOnline) return false;
        if (activeFilter === "__pinned__" && !p.pinned) return false;
        if (
          activeFilter !== "__all__" &&
          activeFilter !== "__online__" &&
          activeFilter !== "__pinned__" &&
          (p.group || "").trim() !== activeFilter
        ) {
          return false;
        }
        if (!q) return true;
        return (
          (p.name || "").toLowerCase().includes(q) ||
          norm.includes(q.replace(/[-\s]/g, "")) ||
          (p.group || "").toLowerCase().includes(q)
        );
      })
      .sort((a, b) => {
        if (Boolean(a.pinned) !== Boolean(b.pinned)) return a.pinned ? -1 : 1;
        const aOn = Boolean(onlineMap[normalizeRoomId(a.room_id)]);
        const bOn = Boolean(onlineMap[normalizeRoomId(b.room_id)]);
        if (aOn !== bOn) return aOn ? -1 : 1;
        return (b.last_connected_at || 0) - (a.last_connected_at || 0);
      });
  }, [peers, onlineMap, query, activeFilter]);

  const openAdd = () => {
    setEditing({ roomId: "", name: "", os: "windows", group: "", pin: "" });
  };

  const openEdit = (peer: RecentPeer) => {
    setEditing({
      roomId: formatRoomId(peer.room_id),
      name: peer.name || "",
      os: peer.os || "windows",
      group: peer.group || "",
      pin: peer.pin || "",
    });
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!editing || !editing.roomId.trim()) return;
    onSavePeer({
      roomId: editing.roomId.trim(),
      name: editing.name.trim(),
      os: editing.os,
      group: editing.group.trim(),
      pin: editing.pin.trim(),
    });
    setEditing(null);
  };

  return (
    <section className="card device-list-card">
      <div className="fleet-toolbar">
        <div className="fleet-title-group">
          <div className="card-title">我的设备</div>
          <span className="badge ok" style={{ padding: "3px 9px" }}>
            <span className="dot" />
            {onlineCount} / {peers.length} 在线
          </span>
        </div>

        <div className="fleet-actions">
          <input
            className="input fleet-search"
            placeholder="搜索设备名 / 设备码 / 分组..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <button
            type="button"
            className="btn"
            onClick={onRefreshPresence}
            disabled={refreshingPresence}
            title="立即刷新所有机器在线状态"
          >
            {refreshingPresence ? "刷新中..." : "刷新状态"}
          </button>
          {onOpenManualConnect && (
            <button type="button" className="btn" onClick={onOpenManualConnect} disabled={connecting}>
              快速连接
            </button>
          )}
          <button type="button" className="btn btn-primary" onClick={openAdd} disabled={connecting}>
            + 添加设备
          </button>
        </div>
      </div>

      <div className="filter-tabs">
        <button
          type="button"
          className={`filter-pill ${activeFilter === "__all__" ? "active" : ""}`}
          onClick={() => setActiveFilter("__all__")}
        >
          全部 ({peers.length})
        </button>
        <button
          type="button"
          className={`filter-pill ${activeFilter === "__online__" ? "active" : ""}`}
          onClick={() => setActiveFilter("__online__")}
        >
          在线 ({onlineCount})
        </button>
        <button
          type="button"
          className={`filter-pill ${activeFilter === "__pinned__" ? "active" : ""}`}
          onClick={() => setActiveFilter("__pinned__")}
        >
          ★ 常用置顶
        </button>
        {groups.map((g) => (
          <button
            key={g}
            type="button"
            className={`filter-pill ${activeFilter === g ? "active" : ""}`}
            onClick={() => setActiveFilter(g)}
          >
            {g}
          </button>
        ))}
      </div>

      {editing && (
        <form className="device-edit-form" onSubmit={handleSubmit}>
          <div className="device-edit-grid">
            <div className="field" style={{ marginBottom: 0 }}>
              <label>设备备注名</label>
              <input
                className="input"
                placeholder="例如：办公室台式机"
                value={editing.name}
                onChange={(e) => setEditing({ ...editing, name: e.target.value })}
              />
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>设备码（9 位数字）</label>
              <input
                className="input"
                placeholder="例如：946-999-455"
                value={editing.roomId}
                onChange={(e) => setEditing({ ...editing, roomId: formatRoomId(e.target.value) })}
                required
              />
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>系统类型</label>
              <select
                className="input"
                value={editing.os}
                onChange={(e) =>
                  setEditing({ ...editing, os: e.target.value as "windows" | "macos" | "linux" })
                }
              >
                <option value="windows">Windows</option>
                <option value="macos">macOS</option>
                <option value="linux">Linux</option>
              </select>
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>分组（可选）</label>
              <input
                className="input"
                placeholder="例如：办公室 / 家里 / 服务器"
                value={editing.group}
                onChange={(e) => setEditing({ ...editing, group: e.target.value })}
              />
            </div>
            <div className="field" style={{ marginBottom: 0 }}>
              <label>固定访问密码（可选）</label>
              <input
                className="input"
                type="password"
                placeholder="保存后双击卡片直接进桌面"
                value={editing.pin}
                onChange={(e) => setEditing({ ...editing, pin: e.target.value })}
              />
            </div>
          </div>
          <div className="row" style={{ justifyContent: "flex-end", marginTop: 12 }}>
            <button type="button" className="btn" onClick={() => setEditing(null)}>
              取消
            </button>
            <button type="submit" className="btn btn-primary">
              保存到设备列表
            </button>
          </div>
        </form>
      )}

      {filteredPeers.length === 0 ? (
        <div className="device-empty">
          {peers.length === 0
            ? "还没有添加任何设备。点击右上角「+ 添加设备」录入你的多台 Windows / macOS 电脑，或点「快速连接」连一次后自动保存。"
            : "当前筛选条件下没有匹配的设备。"}
        </div>
      ) : (
        <div className="device-grid">
          {filteredPeers.map((peer) => {
            const norm = normalizeRoomId(peer.room_id);
            const hasStatus = Object.prototype.hasOwnProperty.call(onlineMap, norm);
            const isOnline = Boolean(onlineMap[norm]);

            return (
              <div
                className={`device-tile ${isOnline ? "is-online" : ""}`}
                key={peer.room_id}
                onDoubleClick={() => !connecting && onQuickConnect(peer)}
                title="双击卡片一键连接"
              >
                <div className="device-tile-top">
                  <div className={`device-avatar ${isOnline ? "online" : ""}`}>
                    {osLabel(peer.os)}
                    <span className={`presence-dot ${isOnline ? "online" : hasStatus ? "offline" : ""}`} />
                  </div>
                  <div className="device-meta">
                    <div className="recent-name">
                      <span className="truncate">{peer.name || formatRoomId(peer.room_id)}</span>
                      {peer.group && <span className="group-tag">{peer.group}</span>}
                    </div>
                    <div className="recent-id">
                      {formatRoomId(peer.room_id)} ·{" "}
                      {isOnline ? "在线" : hasStatus ? "离线" : formatRelativeTime(peer.last_connected_at)}
                    </div>
                  </div>
                  <button
                    type="button"
                    className={`star-btn ${peer.pinned ? "pinned" : ""}`}
                    onClick={() => onTogglePin(peer.room_id)}
                    title={peer.pinned ? "取消置顶" : "置顶常用设备"}
                  >
                    {peer.pinned ? "★" : "☆"}
                  </button>
                </div>

                <div className="device-tile-actions">
                  <button
                    type="button"
                    className={`btn ${isOnline || !hasStatus ? "btn-primary" : ""}`}
                    style={{ flex: 1, padding: "6px 10px", fontSize: 12 }}
                    disabled={connecting}
                    onClick={() => onQuickConnect(peer)}
                  >
                    {peer.pin ? (isOnline ? "立即连接" : "尝试直连") : "输入密码连接"}
                  </button>
                  <button
                    type="button"
                    className="btn"
                    style={{ padding: "6px 9px", fontSize: 12 }}
                    disabled={connecting}
                    onClick={() => openEdit(peer)}
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    className="btn"
                    style={{ padding: "6px 8px", fontSize: 12 }}
                    disabled={connecting}
                    onClick={() => onRemovePeer(peer.room_id)}
                    title="删除设备"
                  >
                    ×
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
};
