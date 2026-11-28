export interface HeroCamera {
  readonly y: number;
  readonly z: number;
  readonly focal: number;
}

export interface ProjectedPoint {
  readonly x: number;
  readonly y: number;
  readonly depth: number;
}

type Vec3 = readonly [number, number, number];

export const HERO_CAMERA: HeroCamera = { y: 0.12, z: 4.6, focal: 3.1 };

const STILL_YAW = 0.42;
const YAW_SPEED = 0.22;

const PHONE_ORIGIN: Vec3 = [-0.98, -0.62, -0.035];
const PHONE_SIZE: Vec3 = [0.4, 1.12, 0.065];
const HOST_ORIGIN: Vec3 = [0.22, -0.62, -0.26];
const HOST_SIZE: Vec3 = [0.84, 0.26, 0.52];

const EDGE_INDEX: readonly (readonly [number, number])[] = [
  [0, 1],
  [2, 3],
  [4, 5],
  [6, 7],
  [0, 2],
  [1, 3],
  [4, 6],
  [5, 7],
  [0, 4],
  [1, 5],
  [2, 6],
  [3, 7],
];

interface SceneColors {
  ink: string;
  slab: string;
  filament: string;
  mist: string;
}

interface Face {
  readonly normal: Vec3;
  readonly indices: readonly [number, number, number, number];
}

const FACES: readonly Face[] = [
  { normal: [1, 0, 0], indices: [1, 3, 7, 5] },
  { normal: [-1, 0, 0], indices: [0, 4, 6, 2] },
  { normal: [0, 1, 0], indices: [2, 6, 7, 3] },
  { normal: [0, -1, 0], indices: [0, 1, 5, 4] },
  { normal: [0, 0, 1], indices: [4, 5, 7, 6] },
  { normal: [0, 0, -1], indices: [0, 2, 3, 1] },
];

function isCanvas(node: Element | null): node is HTMLCanvasElement {
  if (node === null) return false;
  return node.tagName.toUpperCase() === 'CANVAS';
}

function isButton(node: Element | null): node is HTMLButtonElement {
  if (node === null) return false;
  return node.tagName.toUpperCase() === 'BUTTON';
}

export function projectPoint(point: Vec3, yaw: number, camera: HeroCamera): ProjectedPoint | null {
  const [x, y, z] = point;
  const cos = Math.cos(yaw);
  const sin = Math.sin(yaw);
  const xRotated = x * cos + z * sin;
  const zRotated = -x * sin + z * cos;
  const depth = camera.z - zRotated;
  if (depth <= 0.05) return null;
  return {
    x: (xRotated / depth) * camera.focal,
    y: ((y - camera.y) / depth) * camera.focal,
    depth,
  };
}

function rotateY(point: Vec3, yaw: number): Vec3 {
  const [x, y, z] = point;
  const cos = Math.cos(yaw);
  const sin = Math.sin(yaw);
  return [x * cos + z * sin, y, -x * sin + z * cos];
}

function add(origin: Vec3, size: Vec3, x: number, y: number, z: number): Vec3 {
  return [origin[0] + size[0] * x, origin[1] + size[1] * y, origin[2] + size[2] * z];
}

function boxCorners(origin: Vec3, size: Vec3): readonly Vec3[] {
  const corners: Vec3[] = [];
  for (const z of [0, 1]) {
    for (const y of [0, 1]) {
      for (const x of [0, 1]) {
        corners.push(add(origin, size, x, y, z));
      }
    }
  }
  return corners;
}

function cornerAt(corners: readonly Vec3[], index: number): Vec3 | null {
  return corners[index] ?? null;
}

function dot(a: Vec3, b: Vec3): number {
  return a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
}

function place(point: ProjectedPoint, width: number, height: number): { x: number; y: number } {
  const scale = Math.min(width, height) * 0.52;
  return {
    x: width * 0.5 + point.x * scale,
    y: height * 0.5 - point.y * scale,
  };
}

function readColors(view: Window): SceneColors {
  const styles = view.getComputedStyle(view.document.documentElement);
  const dark = view.matchMedia('(prefers-color-scheme: dark)').matches;
  const pick = (name: string, light: string, night: string): string => {
    const value = styles.getPropertyValue(name).trim();
    if (/^(#|rgb|hsl|oklch|color)/i.test(value)) return value;
    return dark ? night : light;
  };
  return {
    ink: pick('--ink', '#102019', '#e7f2ec'),
    slab: pick('--slab', '#f6fbf8', '#d5e6dc'),
    filament: pick('--filament', '#7a4e0c', '#e4c56a'),
    mist: pick('--mist', '#3c5348', '#a9bdb4'),
  };
}

function facesCamera(normal: Vec3, sample: Vec3, yaw: number): boolean {
  const worldNormal = rotateY(normal, yaw);
  const center = rotateY(sample, yaw);
  const toCamera: Vec3 = [-center[0], HERO_CAMERA.y - center[1], HERO_CAMERA.z - center[2]];
  return dot(worldNormal, toCamera) > 0;
}

function drawGround(ctx: CanvasRenderingContext2D, yaw: number, width: number, height: number, color: string): void {
  ctx.beginPath();
  const steps = 48;
  for (let i = 0; i <= steps; i += 1) {
    const t = (i / steps) * Math.PI * 2;
    const point: Vec3 = [Math.cos(t) * 1.15, -0.66, Math.sin(t) * 0.48];
    const projected = projectPoint(point, yaw, HERO_CAMERA);
    if (!projected) continue;
    const screen = place(projected, width, height);
    if (i === 0) ctx.moveTo(screen.x, screen.y);
    else ctx.lineTo(screen.x, screen.y);
  }
  ctx.closePath();
  ctx.fillStyle = color;
  ctx.globalAlpha = 0.14;
  ctx.fill();
  ctx.globalAlpha = 1;
}

function drawBox(
  ctx: CanvasRenderingContext2D,
  origin: Vec3,
  size: Vec3,
  yaw: number,
  width: number,
  height: number,
  colors: SceneColors,
): void {
  const corners = boxCorners(origin, size);
  const light: Vec3 = [-0.25, 0.82, 0.52];
  const faces = FACES.map((face) => {
    const anchor = cornerAt(corners, face.indices[0]);
    if (!anchor || !facesCamera(face.normal, anchor, yaw)) return null;
    const samples = face.indices.map((index) => cornerAt(corners, index));
    if (samples.some((sample) => sample === null)) return null;
    const projected = samples.map((sample) => (sample ? projectPoint(sample, yaw, HERO_CAMERA) : null));
    if (projected.some((sample) => sample === null)) return null;
    const depth = projected.reduce((sum, sample) => sum + (sample ? sample.depth : 0), 0) / projected.length;
    const shade = 0.28 + 0.72 * Math.max(0, dot(rotateY(face.normal, yaw), light));
    return { projected, depth, shade };
  }).filter((face) => face !== null);

  faces.sort((a, b) => b.depth - a.depth);

  for (const face of faces) {
    ctx.beginPath();
    face.projected.forEach((projected, index) => {
      if (!projected) return;
      const screen = place(projected, width, height);
      if (index === 0) ctx.moveTo(screen.x, screen.y);
      else ctx.lineTo(screen.x, screen.y);
    });
    ctx.closePath();
    ctx.fillStyle = colors.slab;
    ctx.globalAlpha = 1;
    ctx.fill();
    ctx.fillStyle = '#102019';
    ctx.globalAlpha = 0.05 + 0.22 * (1 - face.shade);
    ctx.fill();
    ctx.globalAlpha = 1;
  }

  ctx.beginPath();
  ctx.strokeStyle = colors.ink;
  ctx.lineWidth = 1.25;
  ctx.globalAlpha = 0.85;
  for (const [start, end] of EDGE_INDEX) {
    const a = cornerAt(corners, start);
    const b = cornerAt(corners, end);
    if (!a || !b) continue;
    const pa = projectPoint(a, yaw, HERO_CAMERA);
    const pb = projectPoint(b, yaw, HERO_CAMERA);
    if (!pa || !pb) continue;
    const sa = place(pa, width, height);
    const sb = place(pb, width, height);
    ctx.moveTo(sa.x, sa.y);
    ctx.lineTo(sb.x, sb.y);
  }
  ctx.stroke();
  ctx.globalAlpha = 1;
}

function insetFace(origin: Vec3, size: Vec3, margin: number): readonly Vec3[] {
  const z = origin[2] + size[2] + 0.001;
  const x0 = origin[0] + size[0] * margin;
  const x1 = origin[0] + size[0] * (1 - margin);
  const y0 = origin[1] + size[1] * margin;
  const y1 = origin[1] + size[1] * (1 - margin);
  return [
    [x0, y0, z],
    [x1, y0, z],
    [x1, y1, z],
    [x0, y1, z],
  ];
}

function drawScreen(
  ctx: CanvasRenderingContext2D,
  yaw: number,
  width: number,
  height: number,
  colors: SceneColors,
): void {
  const face = insetFace(PHONE_ORIGIN, PHONE_SIZE, 0.22);
  const anchor = face[0];
  if (!anchor || !facesCamera([0, 0, 1], anchor, yaw)) return;
  const projected = face.map((point) => projectPoint(point, yaw, HERO_CAMERA));
  if (projected.some((point) => point === null)) return;
  ctx.beginPath();
  projected.forEach((point, index) => {
    if (!point) return;
    const screen = place(point, width, height);
    if (index === 0) ctx.moveTo(screen.x, screen.y);
    else ctx.lineTo(screen.x, screen.y);
  });
  ctx.closePath();
  ctx.fillStyle = colors.ink;
  ctx.globalAlpha = 0.88;
  ctx.fill();
  ctx.globalAlpha = 1;

  const markA = projectPoint(
    [PHONE_ORIGIN[0] + PHONE_SIZE[0] * 0.3, PHONE_ORIGIN[1] + PHONE_SIZE[1] * 0.62, PHONE_ORIGIN[2] + PHONE_SIZE[2] + 0.004],
    yaw,
    HERO_CAMERA,
  );
  const markB = projectPoint(
    [PHONE_ORIGIN[0] + PHONE_SIZE[0] * 0.7, PHONE_ORIGIN[1] + PHONE_SIZE[1] * 0.62, PHONE_ORIGIN[2] + PHONE_SIZE[2] + 0.004],
    yaw,
    HERO_CAMERA,
  );
  if (!markA || !markB) return;
  const a = place(markA, width, height);
  const b = place(markB, width, height);
  ctx.beginPath();
  ctx.strokeStyle = '#e4c56a';
  ctx.lineWidth = 2;
  ctx.moveTo(a.x, a.y);
  ctx.lineTo(b.x, b.y);
  ctx.stroke();

  const ear = projectPoint(
    [
      PHONE_ORIGIN[0] + PHONE_SIZE[0] * 0.5,
      PHONE_ORIGIN[1] + PHONE_SIZE[1] * 0.93,
      PHONE_ORIGIN[2] + PHONE_SIZE[2] + 0.004,
    ],
    yaw,
    HERO_CAMERA,
  );
  if (!ear) return;
  const earScreen = place(ear, width, height);
  ctx.beginPath();
  ctx.fillStyle = colors.ink;
  ctx.arc(earScreen.x, earScreen.y, Math.max(2.5, Math.min(width, height) * 0.008), 0, Math.PI * 2);
  ctx.fill();
}

function drawWire(
  ctx: CanvasRenderingContext2D,
  yaw: number,
  width: number,
  height: number,
  color: string,
): void {
  const phonePort: Vec3 = [PHONE_ORIGIN[0] + PHONE_SIZE[0], PHONE_ORIGIN[1] + PHONE_SIZE[1] * 0.55, PHONE_ORIGIN[2] + PHONE_SIZE[2] * 0.5];
  const hostPort: Vec3 = [HOST_ORIGIN[0], HOST_ORIGIN[1] + HOST_SIZE[1] * 0.45, HOST_ORIGIN[2] + HOST_SIZE[2] * 0.55];
  const start = rotateY(phonePort, yaw);
  const end = rotateY(hostPort, yaw);
  ctx.beginPath();
  ctx.strokeStyle = color;
  ctx.lineWidth = 2.4;
  const steps = 18;
  for (let i = 0; i <= steps; i += 1) {
    const t = i / steps;
    const sag = Math.sin(Math.PI * t) * 0.26;
    const world: Vec3 = [
      start[0] + (end[0] - start[0]) * t,
      start[1] + (end[1] - start[1]) * t - sag,
      start[2] + (end[2] - start[2]) * t,
    ];
    const projected = projectPoint(world, 0, HERO_CAMERA);
    if (!projected) continue;
    const screen = place(projected, width, height);
    if (i === 0) ctx.moveTo(screen.x, screen.y);
    else ctx.lineTo(screen.x, screen.y);
  }
  ctx.stroke();
}

function drawScene(
  ctx: CanvasRenderingContext2D,
  yaw: number,
  width: number,
  height: number,
  colors: SceneColors,
): void {
  ctx.clearRect(0, 0, width, height);
  ctx.lineJoin = 'round';
  ctx.lineCap = 'round';
  drawGround(ctx, yaw, width, height, colors.ink);
  drawBox(ctx, HOST_ORIGIN, HOST_SIZE, yaw, width, height, colors);
  drawBox(ctx, PHONE_ORIGIN, PHONE_SIZE, yaw, width, height, colors);
  drawScreen(ctx, yaw, width, height, colors);
  drawWire(ctx, yaw, width, height, colors.filament);
}

function prefersMotion(view: Window): boolean {
  return view.matchMedia('(prefers-reduced-motion: no-preference)').matches;
}

function contentVisibilitySupported(): boolean {
  return typeof CSS !== 'undefined' && CSS.supports('content-visibility', 'auto');
}

export function mountHeroScene(doc: Document): void {
  const found = doc.querySelector('[data-hero-scene]');
  if (!isCanvas(found)) return;
  const canvas = found;
  const view = doc.defaultView;
  if (!view) return;

  const context = canvas.getContext('2d');
  if (!context) return;

  const stageNode = canvas.closest('[data-hero-stage]');
  const stage: HTMLElement = stageNode instanceof HTMLElement ? stageNode : canvas;
  const pauseNode = stage.querySelector('[data-hero-pause]');
  const pause = isButton(pauseNode) ? pauseNode : null;
  const pauseLabel = pause?.querySelector('[data-hero-pause-label]') ?? null;

  let colors = readColors(view);
  let frame = 0;
  let pausedByUser = false;
  let offscreen = false;
  let frozenYaw = STILL_YAW;
  let origin = view.performance.now();

  const yawAt = (now: number): number => STILL_YAW + ((now - origin) / 1000) * YAW_SPEED;

  const paint = (yaw: number): void => {
    const rect = canvas.getBoundingClientRect();
    if (rect.width < 2 || rect.height < 2) return;
    const ratio = Math.min(view.devicePixelRatio || 1, 2);
    const bitmapW = Math.round(rect.width * ratio);
    const bitmapH = Math.round(rect.height * ratio);
    if (canvas.width !== bitmapW || canvas.height !== bitmapH) {
      canvas.width = bitmapW;
      canvas.height = bitmapH;
    }
    context.setTransform(ratio, 0, 0, ratio, 0, 0);
    drawScene(context, yaw, rect.width, rect.height, colors);
    frozenYaw = yaw;
  };

  const stop = (): void => {
    if (frame !== 0) view.cancelAnimationFrame(frame);
    frame = 0;
  };

  const tick = (now: number): void => {
    frame = 0;
    const yaw = pausedByUser || !prefersMotion(view) ? frozenYaw : yawAt(now);
    paint(yaw);
    if (!pausedByUser && prefersMotion(view) && !offscreen && !doc.hidden) {
      frame = view.requestAnimationFrame(tick);
    }
  };

  const start = (): void => {
    if (!pause || !prefersMotion(view) || pausedByUser || offscreen || doc.hidden) {
      paint(frozenYaw);
      return;
    }
    if (frame !== 0) return;
    origin = view.performance.now() - ((frozenYaw - STILL_YAW) / YAW_SPEED) * 1000;
    frame = view.requestAnimationFrame(tick);
  };

  pause?.addEventListener('click', () => {
    pausedByUser = !pausedByUser;
    if (pauseLabel) {
      pauseLabel.textContent = pausedByUser ? 'Play motion' : 'Pause motion';
    }
    if (pausedByUser) stop();
    else start();
    paint(frozenYaw);
  });

  const motionQuery = view.matchMedia('(prefers-reduced-motion: no-preference)');
  motionQuery.addEventListener('change', () => {
    if (!prefersMotion(view)) {
      stop();
      paint(STILL_YAW);
      return;
    }
    start();
  });

  const schemeQuery = view.matchMedia('(prefers-color-scheme: dark)');
  schemeQuery.addEventListener('change', () => {
    colors = readColors(view);
    paint(frozenYaw);
  });

  doc.addEventListener('visibilitychange', () => {
    if (doc.hidden) stop();
    else start();
  });

  if (typeof view.ResizeObserver === 'function') {
    const observer = new view.ResizeObserver(() => {
      paint(frozenYaw);
    });
    observer.observe(canvas);
  }

  if (contentVisibilitySupported()) {
    stage.addEventListener('contentvisibilityautostatechange', (event) => {
      if (!('skipped' in event) || typeof event.skipped !== 'boolean') return;
      offscreen = event.skipped;
      if (offscreen) stop();
      else start();
    });
  } else if (typeof view.IntersectionObserver === 'function') {
    const observer = new view.IntersectionObserver(
      (entries) => {
        const entry = entries[0];
        if (!entry) return;
        offscreen = !entry.isIntersecting;
        if (offscreen) stop();
        else start();
      },
      { rootMargin: '200px' },
    );
    observer.observe(stage);
  }

  start();
}
