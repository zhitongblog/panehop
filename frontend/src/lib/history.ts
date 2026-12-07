import { desktopAPI, type RecentPeer } from "./bridge";
import { formatRoomId, normalizeRoomId } from "./webrtc";

const STORAGE_KEY = "panehop_recent_peers_v1";
const MAX_PEERS = 100;

export function loadLocalRecentPeers(): RecentPeer[] {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed as RecentPeer[];
  } catch {
    return [];
  }
}

export async function persistRecentPeers(peers: RecentPeer[]): Promise<void> {
  const trimmed = peers.slice(0, MAX_PEERS);
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(trimmed));
  } catch {
    // Ignore storage quota errors
  }
  const api = desktopAPI();
  if (api?.SaveRecentPeers) {
    try {
      await api.SaveRecentPeers(trimmed);
    } catch {
      // Ignore transient bridge errors
    }
  }
}

export function upsertRecentPeer(
  list: RecentPeer[],
  entry: {
    roomId: string;
    name?: string;
    os?: "windows" | "macos" | "linux";
    group?: string;
    pinned?: boolean;
    pin: string;
    rememberPin: boolean;
    signalingUrl?: string;
    accessKey?: string;
    touchTimestamp?: boolean;
  }
): RecentPeer[] {
  const norm = normalizeRoomId(entry.roomId);
  if (!norm) return list;
  const formatted = formatRoomId(norm);
  const existing = list.find((p) => normalizeRoomId(p.room_id) === norm);

  const updated: RecentPeer = {
    room_id: formatted,
    name: entry.name?.trim() || existing?.name || formatted,
    os: entry.os || existing?.os || "windows",
    group: entry.group !== undefined ? entry.group.trim() : existing?.group || "",
    pinned: entry.pinned !== undefined ? entry.pinned : existing?.pinned || false,
    pin: entry.rememberPin ? entry.pin : existing?.pin || "",
    signaling_url: entry.signalingUrl || existing?.signaling_url || "",
    access_key: entry.accessKey || existing?.access_key || "",
    last_connected_at: entry.touchTimestamp === false ? existing?.last_connected_at || 0 : Date.now(),
  };

  const rest = list.filter((p) => normalizeRoomId(p.room_id) !== norm);
  return [updated, ...rest].slice(0, MAX_PEERS);
}

export function togglePinPeer(list: RecentPeer[], roomId: string): RecentPeer[] {
  const norm = normalizeRoomId(roomId);
  return list.map((p) =>
    normalizeRoomId(p.room_id) === norm ? { ...p, pinned: !p.pinned } : p
  );
}

export function removeRecentPeer(list: RecentPeer[], roomId: string): RecentPeer[] {
  const norm = normalizeRoomId(roomId);
  return list.filter((p) => normalizeRoomId(p.room_id) !== norm);
}

function wsToHttpOrigin(wsUrl: string): string {
  const trimmed = wsUrl.trim();
  try {
    const parsed = new URL(trimmed);
    const proto = parsed.protocol === "wss:" ? "https:" : parsed.protocol === "ws:" ? "http:" : parsed.protocol;
    return `${proto}//${parsed.host}`;
  } catch {
    return trimmed
      .replace(/^wss:\/\//, "https://")
      .replace(/^ws:\/\//, "http://")
      .replace(/\?.*$/, "")
      .replace(/\/ws\/?$/, "")
      .replace(/\/$/, "");
  }
}

export interface CloudFleetDevice {
  room_id: string;
  name: string;
  os: string;
  group: string;
  version: string;
  local_ip: string;
  last_seen: number;
  online: boolean;
}

export async function fetchFleetDevices(
  signalingUrl: string,
  accessKey: string
): Promise<CloudFleetDevice[] | null> {
  if (!signalingUrl) return null;
  try {
    const origin = wsToHttpOrigin(signalingUrl);
    const url = new URL(`${origin}/api/devices`);
    if (accessKey.trim()) {
      url.searchParams.set("key", accessKey.trim());
    }
    const controller = new AbortController();
    const timer = window.setTimeout(() => controller.abort(), 5000);
    let resp: Response;
    try {
      resp = await fetch(url.toString(), { signal: controller.signal });
    } finally {
      window.clearTimeout(timer);
    }
    if (!resp.ok) return null;
    const data = (await resp.json()) as { devices?: CloudFleetDevice[] };
    return Array.isArray(data.devices) ? data.devices : [];
  } catch {
    return null;
  }
}

export async function deleteFleetDevice(
  signalingUrl: string,
  accessKey: string,
  roomId: string
): Promise<void> {
  const norm = normalizeRoomId(roomId);
  if (!signalingUrl || !norm) return;
  try {
    const origin = wsToHttpOrigin(signalingUrl);
    const url = new URL(`${origin}/api/devices`);
    url.searchParams.set("id", norm);
    if (accessKey.trim()) {
      url.searchParams.set("key", accessKey.trim());
    }
    await fetch(url.toString(), { method: "DELETE" });
  } catch {
    // Ignore transient network errors
  }
}

export function mergeFleetDevices(
  localPeers: RecentPeer[],
  cloudDevices: CloudFleetDevice[],
  ownDeviceId: string,
  defaultPin: string,
  signalingUrl: string,
  accessKey: string
): { peers: RecentPeer[]; onlineMap: Record<string, boolean> } {
  const ownNorm = normalizeRoomId(ownDeviceId);
  const byId = new Map<string, RecentPeer>();
  for (const p of localPeers) {
    const norm = normalizeRoomId(p.room_id);
    if (norm) byId.set(norm, p);
  }

  const onlineMap: Record<string, boolean> = {};
  for (const dev of cloudDevices) {
    const norm = normalizeRoomId(dev.room_id);
    if (!norm) continue;
    onlineMap[norm] = Boolean(dev.online);
    if (ownNorm && norm === ownNorm) continue;

    const existing = byId.get(norm);
    const osNorm =
      dev.os === "macos" || dev.os === "linux" || dev.os === "windows"
        ? dev.os
        : existing?.os || "windows";

    if (existing) {
      byId.set(norm, {
        ...existing,
        name: existing.name && existing.name !== existing.room_id ? existing.name : dev.name || existing.name,
        os: osNorm,
        group: existing.group || dev.group || "",
        pin: existing.pin || defaultPin || "",
        signaling_url: existing.signaling_url || signalingUrl,
        access_key: existing.access_key || accessKey,
      });
    } else {
      const formatted = formatRoomId(norm);
      byId.set(norm, {
        room_id: formatted,
        name: dev.name || formatted,
        os: osNorm,
        group: dev.group || "",
        pinned: false,
        pin: defaultPin || "",
        signaling_url: signalingUrl,
        access_key: accessKey,
        last_connected_at: dev.last_seen || 0,
      });
    }
  }

  return {
    peers: Array.from(byId.values()).slice(0, MAX_PEERS),
    onlineMap,
  };
}

export async function fetchDevicePresence(
  signalingUrl: string,
  accessKey: string,
  roomIds: string[]
): Promise<Record<string, boolean> | null> {
  const cleaned = roomIds.map((id) => normalizeRoomId(id)).filter(Boolean);
  if (!signalingUrl || cleaned.length === 0) return null;

  try {
    const origin = wsToHttpOrigin(signalingUrl);
    const url = new URL(`${origin}/api/presence`);
    url.searchParams.set("ids", cleaned.join(","));
    if (accessKey.trim()) {
      url.searchParams.set("key", accessKey.trim());
    }
    const controller = new AbortController();
    const timer = window.setTimeout(() => controller.abort(), 5000);
    let resp: Response;
    try {
      resp = await fetch(url.toString(), { signal: controller.signal });
    } finally {
      window.clearTimeout(timer);
    }
    if (!resp.ok) return null;
    const data = (await resp.json()) as { online?: Record<string, boolean> };
    return data.online ?? {};
  } catch {
    return null;
  }
}
