import test from 'node:test';
import assert from 'node:assert/strict';
import * as THREE from 'three';
import { yawAfterHorizontalDrag } from '../src/hero-scene.ts';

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
