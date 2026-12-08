import { expect, it } from "vitest";
import { keyboardOverlap } from "./keyboardInset";

it("returns the overlap when the visual viewport is shorter, and zero otherwise", () => {
  expect({
    shorter: keyboardOverlap(844, 500),
    equal: keyboardOverlap(844, 844),
    taller: keyboardOverlap(844, 900),
    missing: keyboardOverlap(844, undefined),
  }).toEqual({
    shorter: 344,
    equal: 0,
    taller: 0,
    missing: 0,
  });
});
