import * as THREE from 'three';
import { RoundedBoxGeometry } from 'three/addons/geometries/RoundedBoxGeometry.js';

export const YAW_PER_PIXEL = -0.008;

const PITCH_PER_PIXEL = 0.004;
const PITCH_LIMIT = 0.45;
const IDLE_YAW = 0.18;

export function yawAfterHorizontalDrag(yaw: number, deltaX: number): number {
  return yaw + deltaX * YAW_PER_PIXEL;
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

function drawSession(ctx: CanvasRenderingContext2D, width: number, height: number): void {
  ctx.fillStyle = '#f6f6f6';
  ctx.fillRect(0, 0, width, height);
  ctx.fillStyle = '#1a1a1a';
  ctx.font = '600 54px sans-serif';
  ctx.fillText('session', 56, 140);
  ctx.fillStyle = '#5a5a5a';
  ctx.font = '36px sans-serif';
  ctx.fillText('12 min', 56, 200);
  ctx.fillStyle = '#1a1a1a';
  ctx.font = '40px ui-monospace, monospace';
  const lines = ['+ checkpoint', '+ engine.go', '− token limit', '  waiting'];
  lines.forEach((line, index) => {
    ctx.fillText(line, 56, 320 + index * 72);
  });
  ctx.fillStyle = '#1a1a1a';
  ctx.beginPath();
  ctx.roundRect(56, height - 220, width - 112, 110, 18);
  ctx.fill();
  ctx.fillStyle = '#f6f6f6';
  ctx.font = '600 46px sans-serif';
  ctx.fillText('Allow', 78, height - 150);
}

interface Palette {
  body: number;
  plate: number;
  cable: number;
  shadow: number;
}

function paletteFor(dark: boolean): Palette {
  if (dark) return { body: 0xe6e6e6, plate: 0xcfcfcf, cable: 0xf4f4f4, shadow: 0.4 };
  return { body: 0x1c1c1c, plate: 0x3a3a3a, cable: 0x1a1a1a, shadow: 0.18 };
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
  const camera = new THREE.PerspectiveCamera(30, 1, 0.1, 30);
  camera.position.set(0, 0.28, 4.05);
  camera.lookAt(0.06, 0.02, 0);

  const key = new THREE.DirectionalLight(0xffffff, 2.4);
  key.position.set(1.1, 6.4, 3.6);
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

  const rig = new THREE.Group();
  scene.add(rig);

  const screenCanvas = doc.createElement('canvas');
  screenCanvas.width = 512;
  screenCanvas.height = 980;
  const screenCtx = screenCanvas.getContext('2d');
  if (screenCtx) drawSession(screenCtx, screenCanvas.width, screenCanvas.height);
  const screenTexture = new THREE.CanvasTexture(screenCanvas);
  screenTexture.colorSpace = THREE.SRGBColorSpace;
  screenTexture.anisotropy = 8;

  const phoneW = 0.68;
  const phoneH = 1.44;
  const phoneD = 0.078;
  const phone = new THREE.Group();
  phone.position.set(-0.64, 0.06, 0);
  const body = new THREE.Mesh(
    new RoundedBoxGeometry(phoneW, phoneH, phoneD, 4, 0.03),
    new THREE.MeshStandardMaterial({ color: 0x1c1c1c, metalness: 0.72, roughness: 0.32 }),
  );
  body.castShadow = true;
  phone.add(body);
  const screen = new THREE.Mesh(
    new THREE.PlaneGeometry(0.58, 1.22),
    new THREE.MeshBasicMaterial({ map: screenTexture, toneMapped: false }),
  );
  screen.position.z = phoneD / 2 + 0.001;
  phone.add(screen);
  const speaker = new THREE.Mesh(
    new RoundedBoxGeometry(0.14, 0.018, 0.006, 2, 0.006),
    new THREE.MeshStandardMaterial({ color: 0x2a2a2a, metalness: 0.4, roughness: 0.5 }),
  );
  speaker.position.set(0, phoneH / 2 - 0.09, phoneD / 2 + 0.001);
  phone.add(speaker);
  rig.add(phone);

  const plateW = 1.02;
  const plateH = 0.052;
  const plateD = 0.66;
  const plateGeo = new RoundedBoxGeometry(plateW, plateH, plateD, 2, 0.012);
  const plates: import('three').Mesh[] = [];
  const stackX = 0.78;
  const stackBase = -0.16;
  for (let index = 0; index < 5; index += 1) {
    const plate = new THREE.Mesh(
      plateGeo,
      new THREE.MeshStandardMaterial({ color: 0x3a3a3a, metalness: 0.45, roughness: 0.42 }),
    );
    plate.position.set(stackX - index * 0.015, stackBase + index * 0.072, index * 0.01);
    plate.scale.x = 1 - index * 0.035;
    plate.castShadow = true;
    plate.receiveShadow = true;
    plates.push(plate);
    rig.add(plate);
  }

  const top = plates[4];
  const cable = new THREE.Mesh(
    new THREE.TubeGeometry(
      new THREE.QuadraticBezierCurve3(
        new THREE.Vector3(phone.position.x + phoneW / 2, phone.position.y, 0.02),
        new THREE.Vector3(0.08, -0.08, 0.08),
        new THREE.Vector3(stackX - plateW / 2, top ? top.position.y : 0, 0.02),
      ),
      48,
      0.016,
      8,
      false,
    ),
    new THREE.MeshStandardMaterial({ color: 0x1a1a1a, metalness: 0.35, roughness: 0.4 }),
  );
  cable.castShadow = true;
  rig.add(cable);

  const shadow = new THREE.Mesh(
    new THREE.PlaneGeometry(8, 8),
    new THREE.ShadowMaterial({ opacity: 0.18 }),
  );
  shadow.rotation.x = -Math.PI / 2;
  shadow.position.y = -0.86;
  shadow.receiveShadow = true;
  scene.add(shadow);

  const bodyMat = body.material;
  const cableMat = cable.material;
  const speakerMat = speaker.material;
  if (!(bodyMat instanceof THREE.MeshStandardMaterial)) return;
  if (!(cableMat instanceof THREE.MeshStandardMaterial)) return;
  if (!(speakerMat instanceof THREE.MeshStandardMaterial)) return;
  const plateMats = plates.map((plate) => plate.material).filter((material) => material instanceof THREE.MeshStandardMaterial);
  const shadowMat = shadow.material;
  if (!(shadowMat instanceof THREE.ShadowMaterial)) return;

  const applyPalette = (dark: boolean): void => {
    const palette = paletteFor(dark);
    bodyMat.color.setHex(palette.body);
    speakerMat.color.setHex(dark ? 0xbdbdbd : 0x2a2a2a);
    cableMat.color.setHex(palette.cable);
    for (const material of plateMats) material.color.setHex(palette.plate);
    shadowMat.opacity = palette.shadow;
  };

  let yaw = -0.58;
  let pitch = -0.16;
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
    camera.aspect = width / height;
    camera.updateProjectionMatrix();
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
        yaw += dt * IDLE_YAW;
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

  const stage = canvas.parentElement;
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
