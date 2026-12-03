import React, { useState } from "react";
import type { RecentPeer } from "../lib/bridge";
import { formatRoomId } from "../lib/webrtc";

interface Props {
  peers: RecentPeer[];
  connecting: boolean;
  onQuickConnect: (peer: RecentPeer) => void;
  onSavePeer: (peer: { roomId: string; name: string; pin: string }) => void;
  onRemovePeer: (roomId: string) => void;
}

function formatRelativeTime(ts?: number): string {
  if (!ts) return "手动添加";
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return "刚刚连接";
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时前`;
  return `${Math.floor(diffSec / 86400)} 天前`;
}

export const DeviceListCard: React.FC<Props> = ({
  peers,
  connecting,
  onQuickConnect,
  onSavePeer,
  onRemovePeer,
}) => {
  const [editing, setEditing] = useState<{ roomId: string; name: string; pin: string } | null>(null);

  const openAdd = () => {
    setEditing({ roomId: "", name: "", pin: "" });
  };

  const openEdit = (peer: RecentPeer) => {
    setEditing({
      roomId: formatRoomId(peer.room_id),
      name: peer.name || "",
      pin: peer.pin || "",
    });
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!editing || !editing.roomId.trim()) return;
    onSavePeer({
      roomId: editing.roomId.trim(),
      name: editing.name.trim(),
      pin: editing.pin.trim(),
    });
    setEditing(null);
  };

  return (
    <section className="card device-list-card">
      <div className="card-header" style={{ marginBottom: 14 }}>
        <div className="row">
          <div className="card-title">历史访问与我的设备</div>
          <span className="badge">{peers.length} 台设备</span>
        </div>
        <button type="button" className="btn" onClick={openAdd} disabled={connecting}>
          + 添加设备
        </button>
      </div>

      {editing && (
        <form className="device-edit-form" onSubmit={handleSubmit}>
          <div className="device-edit-grid">
            <div className="field" style={{ marginBottom: 0 }}>
              <label>设备备注名</label>
              <input
                className="input"
                placeholder="例如：办公室 Win11"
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
              <label>固定访问密码（可选）</label>
              <input
                className="input"
                type="password"
                placeholder="保存后支持一键直连"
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
              保存设备
            </button>
          </div>
        </form>
      )}

      {peers.length === 0 ? (
        <div className="device-empty">
          暂无历史访问设备。连接过任意设备后会自动保存在这里，也可以点击右上角「+ 添加设备」预先录入你的 Windows / macOS 机器。
        </div>
      ) : (
        <div className="device-grid">
          {peers.map((peer) => (
            <div className="device-tile" key={peer.room_id}>
              <div className="device-tile-top">
                <div className="device-avatar">PC</div>
                <div className="device-meta">
                  <div className="recent-name">
                    <span>{peer.name || formatRoomId(peer.room_id)}</span>
                    {peer.pin && <span className="recent-pin-tag">已存密码</span>}
                  </div>
                  <div className="recent-id">
                    {formatRoomId(peer.room_id)} · {formatRelativeTime(peer.last_connected_at)}
                  </div>
                </div>
              </div>
              <div className="device-tile-actions">
                <button
                  type="button"
                  className="btn btn-primary"
                  style={{ flex: 1, padding: "6px 10px", fontSize: 12 }}
                  disabled={connecting}
                  onClick={() => onQuickConnect(peer)}
                >
                  {peer.pin ? "一键直连" : "填入设备码"}
                </button>
                <button
                  type="button"
                  className="btn"
                  style={{ padding: "6px 10px", fontSize: 12 }}
                  disabled={connecting}
                  onClick={() => openEdit(peer)}
                >
                  编辑
                </button>
                <button
                  type="button"
                  className="btn"
                  style={{ padding: "6px 9px", fontSize: 12 }}
                  disabled={connecting}
                  onClick={() => onRemovePeer(peer.room_id)}
                  title="删除"
                >
                  ×
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
};
