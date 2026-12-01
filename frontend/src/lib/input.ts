export interface NormalizedPoint {
  x: number;
  y: number;
  inside: boolean;
}

/**
 * Maps a pointer event on an `object-fit: contain` <video> element into normalized [0, 1]
 * coordinates of the actual remote display frame (ignoring black letterbox bars).
 */
export function mapVideoCoordinates(
  video: HTMLVideoElement,
  clientX: number,
  clientY: number
): NormalizedPoint {
  const rect = video.getBoundingClientRect();
  const vw = video.videoWidth || rect.width;
  const vh = video.videoHeight || rect.height;
  if (rect.width <= 0 || rect.height <= 0 || vw <= 0 || vh <= 0) {
    return { x: 0, y: 0, inside: false };
  }

  const videoAspect = vw / vh;
  const boxAspect = rect.width / rect.height;

  let renderW = rect.width;
  let renderH = rect.height;
  let offsetX = 0;
  let offsetY = 0;

  if (boxAspect > videoAspect) {
    renderH = rect.height;
    renderW = renderH * videoAspect;
    offsetX = (rect.width - renderW) / 2;
  } else {
    renderW = rect.width;
    renderH = renderW / videoAspect;
    offsetY = (rect.height - renderH) / 2;
  }

  const relX = (clientX - rect.left - offsetX) / renderW;
  const relY = (clientY - rect.top - offsetY) / renderH;
  const inside = relX >= 0 && relX <= 1 && relY >= 0 && relY <= 1;

  return {
    x: Math.max(0, Math.min(1, relX)),
    y: Math.max(0, Math.min(1, relY)),
    inside,
  };
}
