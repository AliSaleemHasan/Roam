import test from 'node:test';
import assert from 'node:assert/strict';
import * as THREE from 'three';
import { YAW_LIMIT, yawAfterHorizontalDrag } from '../src/hero-scene.ts';

test('dragging right brings the phone side toward the camera', () => {
  const yaw = yawAfterHorizontalDrag(0, 40);
  assert.ok(yaw < 0);

  const rig = new THREE.Object3D();
  const mark = new THREE.Object3D();
  mark.position.set(1, 0, 0);
  rig.add(mark);
  rig.rotation.y = yaw;
  rig.updateMatrixWorld(true);
  const world = mark.getWorldPosition(new THREE.Vector3());
  assert.ok(world.z > 0);
});

test('a long drag keeps the screen facing the camera', () => {
  const yaw = yawAfterHorizontalDrag(0, 8000);
  assert.ok(yaw >= -YAW_LIMIT);
  assert.ok(yaw <= YAW_LIMIT);

  const rig = new THREE.Object3D();
  const screen = new THREE.Object3D();
  screen.position.set(0, 0, 1);
  rig.add(screen);
  rig.rotation.y = yaw;
  rig.updateMatrixWorld(true);
  const world = screen.getWorldPosition(new THREE.Vector3());
  assert.ok(world.z > 0.5);
});
