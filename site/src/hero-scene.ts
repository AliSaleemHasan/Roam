import * as THREE from 'three';

export const YAW_PER_PIXEL = -0.008;
export const YAW_LIMIT = 0.62;

const PITCH_PER_PIXEL = 0.004;
const PITCH_LIMIT = 0.32;
const IDLE_YAW = 0.18;

export function clampYaw(yaw: number): number {
  return Math.min(YAW_LIMIT, Math.max(-YAW_LIMIT, yaw));
}

export function yawAfterHorizontalDrag(yaw: number, deltaX: number): number {
  return clampYaw(yaw + deltaX * YAW_PER_PIXEL);
}

function clampPitch(pitch: number): number {
  return Math.min(PITCH_LIMIT, Math.max(-PITCH_LIMIT, pitch));
}

function isCanvas(node: Element | null): node is HTMLCanvasElement {
  if (node === null) return false;
  return node.tagName.toUpperCase() === 'CANVAS';
}

function isButton(node: Element | null): node is HTMLButtonElement {
  if (node === null) return false;
  return node.tagName.toUpperCase() === 'BUTTON';
}

function prefersMotion(view: Window): boolean {
  return view.matchMedia('(prefers-reduced-motion: no-preference)').matches;
}

function contentVisibilitySupported(): boolean {
  return typeof CSS !== 'undefined' && CSS.supports('content-visibility', 'auto');
}

function phoneOutline(width: number, height: number, radius: number): THREE.Shape {
  const shape = new THREE.Shape();
  const x = -width / 2;
  const y = -height / 2;
  shape.moveTo(x + radius, y);
  shape.lineTo(x + width - radius, y);
  shape.absarc(x + width - radius, y + radius, radius, -Math.PI / 2, 0, false);
  shape.lineTo(x + width, y + height - radius);
  shape.absarc(x + width - radius, y + height - radius, radius, 0, Math.PI / 2, false);
  shape.lineTo(x + radius, y + height);
  shape.absarc(x + radius, y + height - radius, radius, Math.PI / 2, Math.PI, false);
  shape.lineTo(x, y + radius);
  shape.absarc(x + radius, y + radius, radius, Math.PI, Math.PI * 1.5, false);
  return shape;
}

function drawLock(ctx: CanvasRenderingContext2D, x: number, y: number, size: number): void {
  ctx.beginPath();
  ctx.arc(x, y, size * 0.28, Math.PI, 0);
  ctx.stroke();
  ctx.fillRect(x - size * 0.34, y, size * 0.68, size * 0.52);
}

function drawSession(ctx: CanvasRenderingContext2D, width: number, height: number): void {
  ctx.clearRect(0, 0, width, height);
  const radius = width * 0.11;
  ctx.beginPath();
  ctx.roundRect(0, 0, width, height, radius);
  ctx.clip();
  ctx.fillStyle = '#f4f4f2';
  ctx.fillRect(0, 0, width, height);

  const pad = width * 0.08;
  ctx.fillStyle = '#1c1c1e';
  ctx.beginPath();
  ctx.roundRect(width * 0.34, height * 0.018, width * 0.32, height * 0.014, 40);
  ctx.fill();

  ctx.font = `600 ${Math.round(width * 0.046)}px sans-serif`;
  ctx.fillText('9:41', pad, height * 0.068);
  ctx.textAlign = 'right';
  ctx.fillText('roam', width - pad, height * 0.068);
  ctx.textAlign = 'left';

  const bannerY = height * 0.09;
  const bannerH = height * 0.1;
  ctx.fillStyle = '#1c1c1e';
  ctx.beginPath();
  ctx.roundRect(pad, bannerY, width - pad * 2, bannerH, 22);
  ctx.fill();
  ctx.strokeStyle = '#f4f4f2';
  ctx.lineWidth = Math.max(3, width * 0.012);
  ctx.fillStyle = '#f4f4f2';
  drawLock(ctx, pad + width * 0.09, bannerY + bannerH * 0.38, width * 0.07);
  ctx.fillStyle = '#f4f4f2';
  ctx.font = `600 ${Math.round(width * 0.042)}px sans-serif`;
  ctx.fillText('Tailscale', pad + width * 0.18, bannerY + bannerH * 0.42);
  ctx.font = `${Math.round(width * 0.03)}px sans-serif`;
  ctx.fillText('tsnet · private link', pad + width * 0.18, bannerY + bannerH * 0.72);

  ctx.fillStyle = '#1c1c1e';
  ctx.font = `600 ${Math.round(width * 0.05)}px sans-serif`;
  ctx.fillText('Voice to the model', pad, height * 0.25);
  ctx.fillStyle = '#5e5e5e';
  ctx.font = `${Math.round(width * 0.03)}px sans-serif`;
  ctx.fillText('Hold the mic. The agent hears you.', pad, height * 0.282);

  ctx.fillStyle = '#ffffff';
  ctx.beginPath();
  ctx.roundRect(pad, height * 0.31, width - pad * 2, height * 0.28, 28);
  ctx.fill();
  const bars = [0.35, 0.7, 0.45, 0.9, 0.55, 0.8, 0.4, 0.65, 0.5];
  const barZone = height * 0.08;
  const barW = width * 0.028;
  const barGap = width * 0.018;
  const barsWidth = bars.length * barW + (bars.length - 1) * barGap;
  let barX = (width - barsWidth) / 2;
  const barBase = height * 0.42;
  ctx.fillStyle = '#1c1c1e';
  for (const level of bars) {
    const barH = barZone * level;
    ctx.beginPath();
    ctx.roundRect(barX, barBase - barH, barW, barH, barW / 2);
    ctx.fill();
    barX += barW + barGap;
  }
  ctx.font = `600 ${Math.round(width * 0.036)}px sans-serif`;
  ctx.fillText('“Resume the checkpoint”', pad * 1.5, height * 0.5);
  ctx.fillStyle = '#5e5e5e';
  ctx.font = `${Math.round(width * 0.028)}px sans-serif`;
  ctx.fillText('Voice message · sent', pad * 1.5, height * 0.545);

  ctx.fillStyle = '#1c1c1e';
  ctx.beginPath();
  ctx.roundRect(pad, height * 0.64, width - pad * 2, height * 0.22, 28);
  ctx.fill();
  const mic = width * 0.055;
  ctx.fillStyle = '#f4f4f2';
  ctx.beginPath();
  ctx.roundRect(pad * 1.7, height * 0.7, mic * 0.7, mic, mic);
  ctx.fill();
  ctx.beginPath();
  ctx.arc(pad * 1.7 + mic * 0.35, height * 0.7 + mic * 1.15, mic * 0.48, 0, Math.PI);
  ctx.strokeStyle = '#f4f4f2';
  ctx.lineWidth = Math.max(3, width * 0.01);
  ctx.stroke();
  ctx.font = `600 ${Math.round(width * 0.04)}px sans-serif`;
  ctx.fillText('Hold to speak', pad * 1.7 + mic * 1.5, height * 0.725);
  ctx.font = `${Math.round(width * 0.028)}px sans-serif`;
  ctx.fillText('Only over your tailnet', pad * 1.7 + mic * 1.5, height * 0.775);
}

export function mountHeroScene(doc: Document): void {
  const found = doc.querySelector('[data-hero-scene]');
  if (!isCanvas(found)) return;
  const canvas = found;
  const view = doc.defaultView;
  if (!view) return;
  mount(canvas, view, doc);
}

function mount(canvas: HTMLCanvasElement, view: Window, doc: Document): void {
  let renderer: import('three').WebGLRenderer;
  try {
    renderer = new THREE.WebGLRenderer({ canvas, antialias: true, alpha: true });
  } catch {
    return;
  }
  renderer.setClearColor(0x000000, 0);
  renderer.outputColorSpace = THREE.SRGBColorSpace;
  renderer.toneMapping = THREE.ACESFilmicToneMapping;
  renderer.toneMappingExposure = 1.05;
  renderer.shadowMap.enabled = true;
  renderer.shadowMap.type = THREE.PCFSoftShadowMap;

  const scene = new THREE.Scene();
  const camera = new THREE.PerspectiveCamera(26, 1, 0.1, 30);
  camera.position.set(0, 0.05, 4.7);
  camera.lookAt(0.25, 0, 0);

  const key = new THREE.DirectionalLight(0xffffff, 2.6);
  key.position.set(0.8, 7.2, 4.2);
  key.castShadow = true;
  key.shadow.mapSize.set(1024, 1024);
  key.shadow.camera.near = 0.5;
  key.shadow.camera.far = 14;
  key.shadow.camera.left = -3.5;
  key.shadow.camera.right = 3.5;
  key.shadow.camera.top = 3.5;
  key.shadow.camera.bottom = -3.5;
  scene.add(key);
  scene.add(new THREE.AmbientLight(0xffffff, 0.55));
  const fill = new THREE.DirectionalLight(0xffffff, 0.7);
  fill.position.set(-3.2, 1.4, 2.4);
  scene.add(fill);
  const rim = new THREE.DirectionalLight(0xffffff, 0.9);
  rim.position.set(0.2, 2.2, -3.4);
  scene.add(rim);

  const anchor = new THREE.Group();
  scene.add(anchor);
  const rig = new THREE.Group();
  anchor.add(rig);

  const screenCanvas = doc.createElement('canvas');
  screenCanvas.width = 1024;
  screenCanvas.height = 2100;
  const screenCtx = screenCanvas.getContext('2d');
  if (screenCtx) drawSession(screenCtx, screenCanvas.width, screenCanvas.height);
  const screenTexture = new THREE.CanvasTexture(screenCanvas);
  screenTexture.colorSpace = THREE.SRGBColorSpace;
  screenTexture.anisotropy = 8;

  const phoneWidth = 0.71;
  const phoneHeight = 1.48;
  const phoneDepth = 0.072;
  const bodyGeo = new THREE.ExtrudeGeometry(phoneOutline(phoneWidth, phoneHeight, 0.1), {
    depth: phoneDepth,
    bevelEnabled: true,
    bevelThickness: 0.004,
    bevelSize: 0.004,
    bevelSegments: 2,
    curveSegments: 16,
  });
  bodyGeo.center();
  const frameMaterial = new THREE.MeshPhysicalMaterial({
    color: 0x3a3a3c,
    metalness: 0.78,
    roughness: 0.32,
    clearcoat: 0.25,
    clearcoatRoughness: 0.4,
  });
  const body = new THREE.Mesh(bodyGeo, frameMaterial);
  body.castShadow = true;
  rig.add(body);

  const screen = new THREE.Mesh(
    new THREE.PlaneGeometry(phoneWidth - 0.012, phoneHeight - 0.012),
    new THREE.MeshBasicMaterial({ map: screenTexture, transparent: true, toneMapped: false }),
  );
  screen.position.z = phoneDepth / 2 + 0.006;
  rig.add(screen);

  const glass = new THREE.Mesh(
    new THREE.PlaneGeometry(phoneWidth - 0.01, phoneHeight - 0.01),
    new THREE.MeshPhysicalMaterial({
      color: 0xffffff,
      metalness: 0,
      roughness: 0.08,
      transparent: true,
      opacity: 0.14,
    }),
  );
  glass.position.z = screen.position.z + 0.004;
  rig.add(glass);

  const buttonMaterial = new THREE.MeshStandardMaterial({ color: 0x6a6a6e, metalness: 0.7, roughness: 0.28 });
  const sideButton = (x: number, y: number, length: number): void => {
    const mesh = new THREE.Mesh(new THREE.BoxGeometry(0.012, length, 0.02), buttonMaterial);
    mesh.position.set(x, y, 0);
    mesh.castShadow = true;
    rig.add(mesh);
  };
  sideButton(phoneWidth / 2 + 0.004, 0.18, 0.16);
  sideButton(-phoneWidth / 2 - 0.004, 0.28, 0.1);
  sideButton(-phoneWidth / 2 - 0.004, 0.14, 0.1);

  const shadow = new THREE.Mesh(
    new THREE.PlaneGeometry(4, 4),
    new THREE.ShadowMaterial({ opacity: 0.12 }),
  );
  shadow.rotation.x = -Math.PI / 2;
  shadow.position.y = -phoneHeight / 2 - 0.02;
  shadow.receiveShadow = true;
  anchor.add(shadow);

  const bodyMat = body.material;
  const shadowMat = shadow.material;
  if (!(bodyMat instanceof THREE.MeshPhysicalMaterial)) return;
  if (!(shadowMat instanceof THREE.ShadowMaterial)) return;

  const applyPalette = (dark: boolean): void => {
    bodyMat.color.setHex(dark ? 0xd5d5d8 : 0x3a3a3c);
    bodyMat.metalness = dark ? 0.4 : 0.78;
    bodyMat.roughness = dark ? 0.38 : 0.32;
    buttonMaterial.color.setHex(dark ? 0xbdbdc2 : 0x6a6a6e);
    shadowMat.opacity = dark ? 0.28 : 0.1;
  };

  const frameCamera = (width: number, height: number): void => {
    const aspect = width / Math.max(height, 1);
    camera.aspect = aspect;
    if (aspect < 0.92) {
      anchor.position.set(0, 0.28, 0);
      camera.position.set(0, 0.05, 9.6);
      camera.lookAt(0, 0.2, 0);
    } else {
      anchor.position.set(0.95, -0.05, 0);
      camera.position.set(0, 0.02, 7.1);
      camera.lookAt(0.35, -0.05, 0);
    }
    camera.updateProjectionMatrix();
  };

  let yaw = -0.28;
  let idleSign = 1;
  let pitch = -0.06;
  let yawVelocity = 0;
  let pitchVelocity = 0;
  let dragging = false;
  let paused = false;
  let offscreen = false;
  let lastX = 0;
  let lastY = 0;
  let lastTime = 0;
  let frame = 0;

  const applyTurn = (): void => {
    rig.rotation.y = yaw;
    rig.rotation.x = pitch;
  };

  const resize = (): void => {
    const rect = canvas.getBoundingClientRect();
    const width = Math.max(1, rect.width);
    const height = Math.max(1, rect.height);
    renderer.setPixelRatio(Math.min(view.devicePixelRatio || 1, 2));
    renderer.setSize(width, height, false);
    frameCamera(width, height);
  };

  const render = (): void => {
    applyTurn();
    renderer.render(scene, camera);
  };

  const motionOn = (): boolean => prefersMotion(view) && !paused && !offscreen && !doc.hidden;

  const stop = (): void => {
    if (frame !== 0) view.cancelAnimationFrame(frame);
    frame = 0;
  };

  const tick = (now: number): void => {
    frame = 0;
    const dt = lastTime === 0 ? 0.016 : Math.min(0.05, (now - lastTime) / 1000);
    lastTime = now;
    if (!dragging && motionOn()) {
      if (Math.abs(yawVelocity) > 0.15 || Math.abs(pitchVelocity) > 0.15) {
        yaw = yawAfterHorizontalDrag(yaw, yawVelocity);
        pitch = clampPitch(pitch + pitchVelocity * PITCH_PER_PIXEL);
        const damp = Math.pow(0.08, dt);
        yawVelocity *= damp;
        pitchVelocity *= damp;
      } else {
        const nextYaw = yaw + dt * IDLE_YAW * idleSign;
        const limited = clampYaw(nextYaw);
        if (limited !== nextYaw) idleSign *= -1;
        yaw = limited;
        yawVelocity = 0;
        pitchVelocity = 0;
      }
    }
    render();
    if (dragging || motionOn()) frame = view.requestAnimationFrame(tick);
  };

  const start = (): void => {
    if (frame !== 0 || offscreen || doc.hidden) {
      render();
      return;
    }
    if (!dragging && !motionOn()) {
      render();
      return;
    }
    lastTime = 0;
    frame = view.requestAnimationFrame(tick);
  };

  canvas.addEventListener('pointerdown', (event) => {
    if (event.button !== 0) return;
    canvas.setPointerCapture(event.pointerId);
    dragging = true;
    lastX = event.clientX;
    lastY = event.clientY;
    yawVelocity = 0;
    pitchVelocity = 0;
    start();
  });
  canvas.addEventListener('pointermove', (event) => {
    if (!dragging) return;
    const dx = event.clientX - lastX;
    const dy = event.clientY - lastY;
    lastX = event.clientX;
    lastY = event.clientY;
    yaw = yawAfterHorizontalDrag(yaw, dx);
    pitch = clampPitch(pitch + dy * PITCH_PER_PIXEL);
    yawVelocity = dx;
    pitchVelocity = dy;
  });
  canvas.addEventListener('pointerup', () => {
    dragging = false;
    if (!motionOn()) {
      yawVelocity = 0;
      pitchVelocity = 0;
      stop();
      render();
    }
  });
  canvas.addEventListener('pointercancel', () => {
    dragging = false;
  });
  canvas.addEventListener('keydown', (event) => {
    if (event.key === 'ArrowRight') yaw = yawAfterHorizontalDrag(yaw, 36);
    else if (event.key === 'ArrowLeft') yaw = yawAfterHorizontalDrag(yaw, -36);
    else if (event.key === 'ArrowUp') pitch = clampPitch(pitch - 0.08);
    else if (event.key === 'ArrowDown') pitch = clampPitch(pitch + 0.08);
    else return;
    event.preventDefault();
    render();
  });

  const pauseNode = canvas.parentElement?.querySelector('[data-hero-pause]') ?? null;
  const pause = isButton(pauseNode) ? pauseNode : null;
  const pauseLabel = pause?.querySelector('[data-hero-pause-label]') ?? null;
  pause?.addEventListener('click', () => {
    paused = !paused;
    if (pauseLabel) pauseLabel.textContent = paused ? 'Play motion' : 'Pause motion';
    if (paused) {
      stop();
      render();
      return;
    }
    start();
  });

  const scheme = view.matchMedia('(prefers-color-scheme: dark)');
  const syncScheme = (): void => {
    applyPalette(scheme.matches);
    render();
  };
  scheme.addEventListener('change', syncScheme);
  syncScheme();

  view.matchMedia('(prefers-reduced-motion: no-preference)').addEventListener('change', () => {
    if (!prefersMotion(view)) {
      stop();
      render();
      return;
    }
    start();
  });

  doc.addEventListener('visibilitychange', () => {
    if (doc.hidden) stop();
    else start();
  });

  if (typeof ResizeObserver === 'function') {
    const observer = new ResizeObserver(() => {
      resize();
      render();
    });
    observer.observe(canvas);
  }

  const header = doc.querySelector('.surface-header');
  const raiseHeader = (): void => {
    if (!(header instanceof HTMLElement)) return;
    if (view.scrollY > 8) header.setAttribute('data-raised', 'true');
    else header.removeAttribute('data-raised');
  };
  view.addEventListener('scroll', raiseHeader, { passive: true });
  raiseHeader();

  const stage = canvas.closest('[data-hero-stage]');
  if (stage && contentVisibilitySupported()) {
    stage.addEventListener('contentvisibilityautostatechange', (event) => {
      if (!('skipped' in event) || typeof event.skipped !== 'boolean') return;
      offscreen = event.skipped;
      if (offscreen) stop();
      else start();
    });
  } else if (stage && typeof IntersectionObserver === 'function') {
    const observer = new IntersectionObserver(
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

  resize();
  applyTurn();
  start();
}
