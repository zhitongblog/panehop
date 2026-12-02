import { desktopAPI, type RecentPeer } from "./bridge";
import { formatRoomId, normalizeRoomId } from "./webrtc";

const STORAGE_KEY = "panehop_recent_peers_v1";
const MAX_PEERS = 20;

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
    // Ignore storage quota / private mode errors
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
    pin: string;
    rememberPin: boolean;
    signalingUrl?: string;
    accessKey?: string;
  }
): RecentPeer[] {
  const norm = normalizeRoomId(entry.roomId);
  if (!norm) return list;
  const formatted = formatRoomId(norm);
  const existing = list.find((p) => normalizeRoomId(p.room_id) === norm);

  const updated: RecentPeer = {
    room_id: formatted,
    name: existing?.name || formatted,
    pin: entry.rememberPin ? entry.pin : "",
    signaling_url: entry.signalingUrl || existing?.signaling_url || "",
    access_key: entry.accessKey || existing?.access_key || "",
    last_connected_at: Date.now(),
  };

  const rest = list.filter((p) => normalizeRoomId(p.room_id) !== norm);
  return [updated, ...rest].slice(0, MAX_PEERS);
}

export function renameRecentPeer(list: RecentPeer[], roomId: string, newName: string): RecentPeer[] {
  const norm = normalizeRoomId(roomId);
  const clean = newName.trim();
  return list.map((p) =>
    normalizeRoomId(p.room_id) === norm
      ? { ...p, name: clean || formatRoomId(norm) }
      : p
  );
}

export function removeRecentPeer(list: RecentPeer[], roomId: string): RecentPeer[] {
  const norm = normalizeRoomId(roomId);
  return list.filter((p) => normalizeRoomId(p.room_id) !== norm);
}
