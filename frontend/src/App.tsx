import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  APP_VERSION,
  defaultBrowserSignalingURL,
  desktopAPI,
  isDesktopApp,
  type AppConfig,
  type HostState,
  type RecentPeer,
} from "./lib/bridge";
import {
  deleteFleetDevice,
  fetchDevicePresence,
  fetchFleetDevices,
  loadLocalRecentPeers,
  mergeFleetDevices,
  persistRecentPeers,
  removeRecentPeer,
  togglePinPeer,
  upsertRecentPeer,
} from "./lib/history";
import { formatRoomId, RemoteSession, type StreamStats } from "./lib/webrtc";
import { ConnectCard } from "./components/ConnectCard";
import { DeviceListCard } from "./components/DeviceListCard";
import { GuideSection } from "./components/GuideSection";
import { HostBar } from "./components/HostBar";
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
  const [onlineMap, setOnlineMap] = useState<Record<string, boolean>>({});
  const [refreshingPresence, setRefreshingPresence] = useState(false);

  const [prefillRoomId, setPrefillRoomId] = useState("");
  const [quickConnectOpen, setQuickConnectOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [webTab, setWebTab] = useState<"connect" | "guide">("connect");

  const [connecting, setConnecting] = useState(false);
  const [statusText, setStatusText] = useState("");
  const [errorText, setErrorText] = useState("");
  const [activeRoom, setActiveRoom] = useState("");
  const [remoteStream, setRemoteStream] = useState<MediaStream | null>(null);
  const [stats, setStats] = useState<StreamStats>(EMPTY_STATS);
  const sessionRef = useRef<RemoteSession | null>(null);

  const activeSignalingUrl = hostState?.signaling_url || defaultBrowserSignalingURL();
  const activeAccessKey = hostState?.config.access_key || recentPeers[0]?.access_key || "";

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
    const timer = window.setInterval(pollHostState, 2500);
    return () => clearInterval(timer);
  }, [desktop, pollHostState]);

  const recentPeersRef = useRef<RecentPeer[]>(recentPeers);
  recentPeersRef.current = recentPeers;

  const refreshPresence = useCallback(async () => {
    if (!activeSignalingUrl) return;
    setRefreshingPresence(true);
    try {
      const cloudDevices = await fetchFleetDevices(activeSignalingUrl, activeAccessKey);
      if (cloudDevices.length > 0) {
        const { peers: merged, onlineMap: cloudOnline } = mergeFleetDevices(
          recentPeersRef.current,
          cloudDevices,
          hostState?.device_id || "",
          hostState?.config.fixed_pin || "",
          activeSignalingUrl,
          activeAccessKey
        );
        setRecentPeers(merged);
        setOnlineMap((prev) => ({ ...prev, ...cloudOnline }));
      } else if (recentPeersRef.current.length > 0) {
        const map = await fetchDevicePresence(
          activeSignalingUrl,
          activeAccessKey,
          recentPeersRef.current.map((p) => p.room_id)
        );
        setOnlineMap(map);
      }
    } finally {
      setRefreshingPresence(false);
    }
  }, [activeSignalingUrl, activeAccessKey, hostState?.device_id, hostState?.config.fixed_pin]);

  useEffect(() => {
    if (remoteStream || !activeSignalingUrl) return;
    void refreshPresence();
    const timer = window.setInterval(() => {
      void refreshPresence();
    }, 10000);
    return () => clearInterval(timer);
  }, [remoteStream, activeSignalingUrl, refreshPresence]);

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

  const handleSavePeer = async (entry: {
    roomId: string;
    name: string;
    os: "windows" | "macos" | "linux";
    group: string;
    pin: string;
  }) => {
    const next = upsertRecentPeer(recentPeers, {
      roomId: entry.roomId,
      name: entry.name,
      os: entry.os,
      group: entry.group,
      pin: entry.pin,
      rememberPin: Boolean(entry.pin),
      signalingUrl: activeSignalingUrl,
      accessKey: activeAccessKey,
      touchTimestamp: false,
    });
    setRecentPeers(next);
    await persistRecentPeers(next);
  };

  const handleTogglePin = async (roomId: string) => {
    const next = togglePinPeer(recentPeers, roomId);
    setRecentPeers(next);
    await persistRecentPeers(next);
  };

  const handleRemovePeer = async (roomId: string) => {
    const next = removeRecentPeer(recentPeers, roomId);
    setRecentPeers(next);
    await persistRecentPeers(next);
    void deleteFleetDevice(activeSignalingUrl, activeAccessKey, roomId);
  };

  const handleQuickConnect = (peer: RecentPeer) => {
    if (!peer.pin) {
      setPrefillRoomId(peer.room_id);
      if (desktop) setQuickConnectOpen(true);
      return;
    }
    void handleConnect({
      roomId: peer.room_id,
      pin: peer.pin,
      signalingUrl: (peer.signaling_url || activeSignalingUrl).trim(),
      accessKey: (peer.access_key || activeAccessKey).trim(),
      rememberPin: true,
    });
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

    const resolvedKey = params.accessKey || activeAccessKey;

    const sess = new RemoteSession({
      signalingUrl: params.signalingUrl,
      accessKey: resolvedKey,
      roomId: params.roomId,
      pin: params.pin,
      customTurn,
      onStream: (stream) => {
        setRemoteStream(stream);
        setConnecting(false);
        setQuickConnectOpen(false);
        setRecentPeers((prev) => {
          const next = upsertRecentPeer(prev, {
            roomId: params.roomId,
            pin: params.pin,
            rememberPin: params.rememberPin,
            signalingUrl: params.signalingUrl,
            accessKey: resolvedKey,
            touchTimestamp: true,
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

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="brand">
          <img src="/logo.png" alt="PaneHop" className="brand-icon" style={{ objectFit: "cover" }} />
          <div>
            <div className="brand-title-row">
              <h1>PaneHop</h1>
              <span className="version-badge">v{hostState?.version || APP_VERSION}</span>
            </div>
            <span>开源免费 · 多设备管理 · P2P/IPv6 优先</span>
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
          <HostBar
            state={hostState}
            onRefreshPin={handleRefreshPin}
            onOpenPermission={handleOpenPermission}
            onRefreshPermissions={pollHostState}
          />
          {errorText && !quickConnectOpen && <div className="error-banner">{errorText}</div>}
          {connecting && !quickConnectOpen && (
            <div className="badge ok" style={{ marginBottom: 14, padding: "8px 14px" }}>
              <span className="dot" />
              正在连接 {activeRoom}：{statusText}
            </div>
          )}
          <DeviceListCard
            peers={recentPeers}
            onlineMap={onlineMap}
            connecting={connecting}
            refreshingPresence={refreshingPresence}
            onRefreshPresence={refreshPresence}
            onQuickConnect={handleQuickConnect}
            onOpenManualConnect={() => setQuickConnectOpen(true)}
            onSavePeer={handleSavePeer}
            onTogglePin={handleTogglePin}
            onRemovePeer={handleRemovePeer}
          />
        </main>
      ) : webTab === "guide" ? (
        <main>
          <GuideSection />
        </main>
      ) : (
        <main>
          <DeviceListCard
            peers={recentPeers}
            onlineMap={onlineMap}
            connecting={connecting}
            refreshingPresence={refreshingPresence}
            onRefreshPresence={refreshPresence}
            onQuickConnect={handleQuickConnect}
            onSavePeer={handleSavePeer}
            onTogglePin={handleTogglePin}
            onRemovePeer={handleRemovePeer}
          />
          <div className="grid-single" style={{ marginTop: 20 }}>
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
          <GuideSection />
        </main>
      )}

      {quickConnectOpen && desktop && hostState && (
        <div className="modal-backdrop" onClick={() => !connecting && setQuickConnectOpen(false)}>
          <div className="modal" onClick={(e) => e.stopPropagation()} style={{ padding: 0, background: "transparent", border: "none" }}>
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
        </div>
      )}

      {settingsOpen && hostState && (
        <SettingsModal
          config={hostState.config}
          onSave={handleSaveConfig}
          onImported={(st) => {
            setHostState(st);
            void refreshPresence();
          }}
          onClose={() => setSettingsOpen(false)}
        />
      )}
    </div>
  );
}
