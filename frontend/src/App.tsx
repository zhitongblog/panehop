import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  APP_VERSION,
  defaultBrowserSignalingURL,
  desktopAPI,
  isDesktopApp,
  writeLocalClipboard,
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
import { formatRoomId, normalizeRoomId, RemoteSession, type StreamStats } from "./lib/webrtc";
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

interface ConnectParams {
  roomId: string;
  pin: string;
  signalingUrl: string;
  accessKey: string;
  rememberPin: boolean;
}

interface SessionTab {
  id: string;
  roomId: string;
  label: string;
  remoteOS: "windows" | "macos" | "linux";
  params: ConnectParams;
  session: RemoteSession;
  stream: MediaStream | null;
  stats: StreamStats;
  connecting: boolean;
  statusText: string;
  errorText: string;
}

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

  const [tabs, setTabs] = useState<SessionTab[]>([]);
  const [activeTabId, setActiveTabId] = useState<string>("home");
  const tabsRef = useRef<SessionTab[]>(tabs);
  tabsRef.current = tabs;

  const activeSignalingUrl = hostState?.signaling_url || defaultBrowserSignalingURL();
  const activeAccessKey = hostState?.config.access_key || recentPeers[0]?.access_key || "";

  useEffect(() => {
    return () => {
      for (const t of tabsRef.current) {
        t.session.close();
      }
    };
  }, []);

  const hydratedFromHostRef = useRef(false);

  const pollHostState = useCallback(async () => {
    const api = desktopAPI();
    if (!api) return;
    try {
      const st = await api.GetHostState();
      setHostState(st);
      // Hydrate saved peers from host config.json once on startup; never overwrite
      // in-memory merged fleet devices on subsequent 2.5s polls.
      if (!hydratedFromHostRef.current && Array.isArray(st.config.recent_peers) && st.config.recent_peers.length > 0) {
        hydratedFromHostRef.current = true;
        const savedPeers = st.config.recent_peers;
        setRecentPeers((prev) => {
          const byId = new Map<string, RecentPeer>();
          for (const p of savedPeers) {
            const k = normalizeRoomId(p.room_id);
            if (k) byId.set(k, p);
          }
          for (const p of prev) {
            const k = normalizeRoomId(p.room_id);
            if (k && !byId.has(k)) byId.set(k, p);
          }
          return Array.from(byId.values());
        });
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
      if (cloudDevices && cloudDevices.length > 0) {
        const beforeJson = JSON.stringify(recentPeersRef.current);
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
        // Persist newly discovered / updated fleet devices so previously seen devices stay saved.
        if (JSON.stringify(merged) !== beforeJson) {
          void persistRecentPeers(merged);
        }
      } else if (recentPeersRef.current.length > 0) {
        const map = await fetchDevicePresence(
          activeSignalingUrl,
          activeAccessKey,
          recentPeersRef.current.map((p) => p.room_id)
        );
        if (map !== null) {
          setOnlineMap((prev) => ({ ...prev, ...map }));
        }
      }
    } finally {
      setRefreshingPresence(false);
    }
  }, [activeSignalingUrl, activeAccessKey, hostState?.device_id, hostState?.config.fixed_pin]);

  useEffect(() => {
    if (activeTabId !== "home" || !activeSignalingUrl) return;
    void refreshPresence();
    const timer = window.setInterval(() => {
      void refreshPresence();
    }, 10000);
    return () => clearInterval(timer);
  }, [activeTabId, activeSignalingUrl, refreshPresence]);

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

  const handleConnect = async (params: ConnectParams) => {
    const tabId = normalizeRoomId(params.roomId);
    const formattedRoom = formatRoomId(params.roomId);
    if (!tabId) return;

    const existing = tabsRef.current.find((t) => t.id === tabId);
    if (existing && !existing.errorText) {
      setQuickConnectOpen(false);
      setActiveTabId(tabId);
      return;
    }
    if (existing) {
      existing.session.close();
      setTabs((prev) => prev.filter((t) => t.id !== tabId));
    }

    const peerMatch = recentPeersRef.current.find((p) => normalizeRoomId(p.room_id) === tabId);
    const label = peerMatch?.name?.trim() || formattedRoom;
    const remoteOS = peerMatch?.os || "windows";

    const customTurn = hostState?.config.custom_turn_url
      ? {
          url: hostState.config.custom_turn_url,
          username: hostState.config.custom_turn_user,
          credential: hostState.config.custom_turn_pass,
        }
      : undefined;

    const resolvedKey = params.accessKey || activeAccessKey;

    const updateTab = (updater: (t: SessionTab) => SessionTab) => {
      setTabs((prev) => prev.map((t) => (t.id === tabId && t.session === sess ? updater(t) : t)));
    };

    const sess = new RemoteSession({
      signalingUrl: params.signalingUrl,
      accessKey: resolvedKey,
      roomId: params.roomId,
      pin: params.pin,
      customTurn,
      onStream: (stream) => {
        updateTab((t) => ({
          ...t,
          stream,
          connecting: false,
          errorText: "",
        }));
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
      onStats: (s) => {
        updateTab((t) => ({ ...t, stats: s }));
      },
      onStateChange: (msg) => {
        updateTab((t) => ({ ...t, statusText: msg }));
      },
      onClipboard: (text) => {
        void writeLocalClipboard(text);
      },
      onError: (err) => {
        updateTab((t) => ({
          ...t,
          errorText: err,
          connecting: false,
          stream: null,
        }));
      },
      onClosed: () => {
        updateTab((t) => ({
          ...t,
          connecting: false,
          stream: null,
        }));
      },
    });

    const newTab: SessionTab = {
      id: tabId,
      roomId: formattedRoom,
      label,
      remoteOS,
      params: { ...params, accessKey: resolvedKey },
      session: sess,
      stream: null,
      stats: EMPTY_STATS,
      connecting: true,
      statusText: "初始化连接...",
      errorText: "",
    };

    setTabs((prev) => [...prev.filter((t) => t.id !== tabId), newTab]);
    setQuickConnectOpen(false);
    setActiveTabId(tabId);
    await sess.start();
  };

  const handleCloseTab = (tabId: string) => {
    const target = tabsRef.current.find((t) => t.id === tabId);
    target?.session.close();
    const remaining = tabsRef.current.filter((t) => t.id !== tabId);
    setTabs(remaining);
    if (activeTabId === tabId) {
      setActiveTabId(remaining.length > 0 ? remaining[remaining.length - 1].id : "home");
    }
  };

  const handleReconnectTab = (tabId: string) => {
    const target = tabsRef.current.find((t) => t.id === tabId);
    if (!target) return;
    const savedParams = target.params;
    target.session.close();
    setTabs((prev) => prev.filter((t) => t.id !== tabId));
    void handleConnect(savedParams);
  };

  const hasTabs = tabs.length > 0;
  const showingRemote = activeTabId !== "home" && tabs.some((t) => t.id === activeTabId);

  return (
    <>
      {hasTabs && (
        <div className="session-tabbar">
          <button
            type="button"
            className={`session-tab ${activeTabId === "home" ? "active" : ""}`}
            onClick={() => setActiveTabId("home")}
            title="返回设备列表连接更多设备"
          >
            <span>🏠</span>
            <span>设备列表</span>
          </button>
          <div className="session-tab-list">
            {tabs.map((tab) => {
              const isCurrent = activeTabId === tab.id;
              const dotClass = tab.errorText
                ? "err"
                : tab.stream && tab.stats.connectionType !== "CONNECTING"
                ? "ok"
                : "warn";
              return (
                <div
                  key={tab.id}
                  className={`session-tab ${isCurrent ? "active" : ""}`}
                  onClick={() => setActiveTabId(tab.id)}
                  title={`${tab.label} (${tab.roomId})`}
                >
                  <span className={`session-tab-dot ${dotClass}`} />
                  <span className="session-tab-label">{tab.label}</span>
                  <button
                    type="button"
                    className="session-tab-close"
                    onClick={(e) => {
                      e.stopPropagation();
                      handleCloseTab(tab.id);
                    }}
                    title="断开并关闭此标签页"
                  >
                    ×
                  </button>
                </div>
              );
            })}
          </div>
          <button
            type="button"
            className="session-tab-add"
            onClick={() => {
              setActiveTabId("home");
              if (desktop) setQuickConnectOpen(true);
            }}
            title="新建远程连接"
          >
            ＋ 新建连接
          </button>
        </div>
      )}

      {tabs.map((tab) => (
        <RemoteStage
          key={tab.id}
          active={activeTabId === tab.id}
          hasTabBar={hasTabs}
          roomId={tab.roomId}
          label={tab.label}
          remoteOS={tab.remoteOS}
          stream={tab.stream}
          session={tab.session}
          stats={tab.stats}
          statusText={tab.statusText}
          errorText={tab.errorText}
          onReconnect={() => handleReconnectTab(tab.id)}
          onDisconnect={() => handleCloseTab(tab.id)}
        />
      ))}

      <div
        className={`app-shell ${hasTabs ? "with-session-tabs" : ""}`}
        style={{ display: showingRemote ? "none" : undefined }}
      >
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
          <DeviceListCard
            peers={recentPeers}
            onlineMap={onlineMap}
            connecting={false}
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
            connecting={false}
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
              connecting={false}
              statusText=""
              errorText=""
              onConnect={handleConnect}
            />
          </div>
          <GuideSection />
        </main>
      )}

      {quickConnectOpen && desktop && hostState && (
        <div className="modal-backdrop" onClick={() => setQuickConnectOpen(false)}>
          <div className="modal" onClick={(e) => e.stopPropagation()} style={{ padding: 0, background: "transparent", border: "none" }}>
            <ConnectCard
              defaultSignalingUrl={activeSignalingUrl}
              defaultAccessKey={hostState.config.access_key}
              prefillRoomId={prefillRoomId}
              showSignalingInput={false}
              connecting={false}
              statusText=""
              errorText=""
              onConnect={handleConnect}
            />
          </div>
        </div>
      )}

      {settingsOpen && hostState && (
        <SettingsModal
          config={hostState.config}
          hostState={hostState}
          onSave={handleSaveConfig}
          onImported={(st) => {
            setHostState(st);
            void refreshPresence();
          }}
          onClose={() => setSettingsOpen(false)}
        />
      )}
      </div>
    </>
  );
}
