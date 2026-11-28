import test from 'node:test';
import assert from 'node:assert/strict';
import { HERO_CAMERA, projectPoint } from '../src/hero-scene.ts';

test('a point on +x at yaw 0 projects to the right of center', () => {
  const projected = projectPoint([1, 0, 0], 0, HERO_CAMERA);
  assert.ok(projected);
  assert.ok(projected.x > 0);
  assert.ok(projected.depth > 0);
});

test('yaw of half a turn puts +x on the left', () => {
  const projected = projectPoint([1, 0, 0], Math.PI, HERO_CAMERA);
  assert.ok(projected);
  assert.ok(projected.x < 0);
});
