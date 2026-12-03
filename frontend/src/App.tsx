import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  defaultBrowserSignalingURL,
  desktopAPI,
  isDesktopApp,
  type AppConfig,
  type HostState,
  type RecentPeer,
} from "./lib/bridge";
import {
  loadLocalRecentPeers,
  persistRecentPeers,
  removeRecentPeer,
  renameRecentPeer,
  upsertRecentPeer,
} from "./lib/history";
import { formatRoomId, RemoteSession, type StreamStats } from "./lib/webrtc";
import { ConnectCard } from "./components/ConnectCard";
import { DeviceListCard } from "./components/DeviceListCard";
import { GuideSection } from "./components/GuideSection";
import { HostCard } from "./components/HostCard";
import { RemoteStage } from "./components/RemoteStage";
import { SettingsModal } from "./components/SettingsModal";

const EMPTY_STATS: StreamStats = {
  connectionType: "CONNECTING",
  ipVersion: "-",
  rttMs: 0,
  fps: 0,
  bitrateMbps: 0,
};

export default function App() {
  const desktop = isDesktopApp();
  const [hostState, setHostState] = useState<HostState | null>(null);
  const [recentPeers, setRecentPeers] = useState<RecentPeer[]>(() => loadLocalRecentPeers());
  const [prefillRoomId, setPrefillRoomId] = useState("");
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [webTab, setWebTab] = useState<"connect" | "guide">("connect");

  const [connecting, setConnecting] = useState(false);
  const [statusText, setStatusText] = useState("");
  const [errorText, setErrorText] = useState("");
  const [activeRoom, setActiveRoom] = useState("");
  const [remoteStream, setRemoteStream] = useState<MediaStream | null>(null);
  const [stats, setStats] = useState<StreamStats>(EMPTY_STATS);
  const sessionRef = useRef<RemoteSession | null>(null);

  const pollHostState = useCallback(async () => {
    const api = desktopAPI();
    if (!api) return;
    try {
      const st = await api.GetHostState();
      setHostState(st);
      if (Array.isArray(st.config.recent_peers) && st.config.recent_peers.length > 0) {
        setRecentPeers(st.config.recent_peers);
      }
    } catch {
      // Ignore transient bridge errors
    }
  }, []);

  useEffect(() => {
    if (!desktop) return;
    pollHostState();
    const timer = window.setInterval(pollHostState, 2000);
    return () => clearInterval(timer);
  }, [desktop, pollHostState]);

  const handleRefreshPin = async () => {
    const api = desktopAPI();
    if (!api) return;
    const st = await api.RefreshPIN();
    setHostState(st);
  };

  const handleSaveConfig = async (cfg: AppConfig) => {
    const api = desktopAPI();
    if (!api) return;
    const st = await api.SaveConfig(cfg);
    setHostState(st);
  };

  const handleOpenPermission = async (kind: "screen" | "accessibility") => {
    const api = desktopAPI();
    if (!api) return;
    await api.OpenPrivacySettings(kind);
  };

  const handleSavePeer = async (entry: { roomId: string; name: string; pin: string }) => {
    const withEntry = upsertRecentPeer(recentPeers, {
      roomId: entry.roomId,
      pin: entry.pin,
      rememberPin: Boolean(entry.pin),
      signalingUrl: hostState?.signaling_url || defaultBrowserSignalingURL(),
      accessKey: hostState?.config.access_key || "",
    });
    const next = entry.name ? renameRecentPeer(withEntry, entry.roomId, entry.name) : withEntry;
    setRecentPeers(next);
    await persistRecentPeers(next);
  };

  const handleQuickConnect = (peer: RecentPeer) => {
    if (!peer.pin) {
      setPrefillRoomId(peer.room_id);
      return;
    }
    void handleConnect({
      roomId: peer.room_id,
      pin: peer.pin,
      signalingUrl: (peer.signaling_url || activeSignalingUrl).trim(),
      accessKey: (peer.access_key || hostState?.config.access_key || "").trim(),
      rememberPin: true,
    });
  };

  const handleRemovePeer = async (roomId: string) => {
    const next = removeRecentPeer(recentPeers, roomId);
    setRecentPeers(next);
    await persistRecentPeers(next);
  };

  const handleConnect = async (params: {
    roomId: string;
    pin: string;
    signalingUrl: string;
    accessKey: string;
    rememberPin: boolean;
  }) => {
    setErrorText("");
    setConnecting(true);
    setStatusText("初始化连接...");
    setStats(EMPTY_STATS);
    setActiveRoom(formatRoomId(params.roomId));

    const customTurn = hostState?.config.custom_turn_url
      ? {
          url: hostState.config.custom_turn_url,
          username: hostState.config.custom_turn_user,
          credential: hostState.config.custom_turn_pass,
        }
      : undefined;

    const resolvedKey = params.accessKey || hostState?.config.access_key || "";

    const sess = new RemoteSession({
      signalingUrl: params.signalingUrl,
      accessKey: resolvedKey,
      roomId: params.roomId,
      pin: params.pin,
      customTurn,
      onStream: (stream) => {
        setRemoteStream(stream);
        setConnecting(false);
        setRecentPeers((prev) => {
          const next = upsertRecentPeer(prev, {
            roomId: params.roomId,
            pin: params.pin,
            rememberPin: params.rememberPin,
            signalingUrl: params.signalingUrl,
            accessKey: resolvedKey,
          });
          void persistRecentPeers(next);
          return next;
        });
      },
      onStats: (s) => setStats(s),
      onStateChange: (msg) => setStatusText(msg),
      onError: (err) => {
        setErrorText(err);
        setConnecting(false);
        setRemoteStream(null);
      },
      onClosed: () => {
        setConnecting(false);
        setRemoteStream(null);
        sessionRef.current = null;
      },
    });
    sessionRef.current = sess;
    await sess.start();
  };

  const handleDisconnect = () => {
    sessionRef.current?.close();
    sessionRef.current = null;
    setRemoteStream(null);
    setConnecting(false);
  };

  if (remoteStream && sessionRef.current) {
    return (
      <RemoteStage
        roomId={activeRoom}
        stream={remoteStream}
        session={sessionRef.current}
        stats={stats}
        onDisconnect={handleDisconnect}
      />
    );
  }

  const activeSignalingUrl = hostState?.signaling_url || defaultBrowserSignalingURL();

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="brand">
          <img src="/logo.png" alt="PaneHop" className="brand-icon" style={{ objectFit: "cover" }} />
          <div>
            <h1>PaneHop</h1>
            <span>开源免费 · P2P/IPv6 优先 · 支持自建与免费中转</span>
          </div>
        </div>
        {desktop && hostState ? (
          <button className="btn" onClick={() => setSettingsOpen(true)}>
            ⚙️ 服务器与中转设置
          </button>
        ) : (
          <div className="row">
            <button
              className={`btn ${webTab === "connect" ? "btn-primary" : ""}`}
              onClick={() => setWebTab("connect")}
            >
              在线远控
            </button>
            <button
              className={`btn ${webTab === "guide" ? "btn-primary" : ""}`}
              onClick={() => setWebTab("guide")}
            >
              下载与 0 元教程
            </button>
            <a
              className="btn"
              href="https://github.com/zhitongblog/panehop/releases/latest"
              target="_blank"
              rel="noreferrer"
              style={{ textDecoration: "none" }}
            >
              ⬇️ 下载客户端
            </a>
            <a
              className="btn"
              href="https://github.com/zhitongblog/panehop"
              target="_blank"
              rel="noreferrer"
              style={{ textDecoration: "none" }}
            >
              GitHub
            </a>
          </div>
        )}
      </header>

      {desktop && hostState ? (
        <main>
          <div className="grid-two">
            <HostCard
              state={hostState}
              onRefreshPin={handleRefreshPin}
              onOpenPermission={handleOpenPermission}
              onRefreshPermissions={pollHostState}
            />
            <ConnectCard
              defaultSignalingUrl={activeSignalingUrl}
              defaultAccessKey={hostState.config.access_key}
              prefillRoomId={prefillRoomId}
              showSignalingInput={false}
              connecting={connecting}
              statusText={statusText}
              errorText={errorText}
              onConnect={handleConnect}
            />
          </div>
          <DeviceListCard
            peers={recentPeers}
            connecting={connecting}
            onQuickConnect={handleQuickConnect}
            onSavePeer={handleSavePeer}
            onRemovePeer={handleRemovePeer}
          />
        </main>
      ) : webTab === "guide" ? (
        <main>
          <GuideSection />
        </main>
      ) : (
        <main>
          <div className="grid-single">
            <ConnectCard
              defaultSignalingUrl={activeSignalingUrl}
              prefillRoomId={prefillRoomId}
              showSignalingInput={true}
              connecting={connecting}
              statusText={statusText}
              errorText={errorText}
              onConnect={handleConnect}
            />
          </div>
          <DeviceListCard
            peers={recentPeers}
            connecting={connecting}
            onQuickConnect={handleQuickConnect}
            onSavePeer={handleSavePeer}
            onRemovePeer={handleRemovePeer}
          />
          <GuideSection />
        </main>
      )}

      {settingsOpen && hostState && (
        <SettingsModal
          config={hostState.config}
          onSave={handleSaveConfig}
          onClose={() => setSettingsOpen(false)}
        />
      )}
    </div>
  );
}
