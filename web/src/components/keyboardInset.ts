import { useEffect, useState } from "react";

export function keyboardOverlap(
  layoutHeight: number,
  visualHeight: number | undefined,
): number {
  if (visualHeight === undefined || visualHeight >= layoutHeight) {
    return 0;
  }
  return layoutHeight - visualHeight;
}

export function useKeyboardOverlap(): number {
  const [overlap, setOverlap] = useState(0);

  useEffect(() => {
    function onResize(): void {
      setOverlap(
        keyboardOverlap(window.innerHeight, window.visualViewport?.height),
      );
    }

    const viewport = window.visualViewport;
    onResize();
    window.addEventListener("resize", onResize);
    if (viewport != null) {
      viewport.addEventListener("resize", onResize);
    }
    return () => {
      window.removeEventListener("resize", onResize);
      if (viewport != null) {
        viewport.removeEventListener("resize", onResize);
      }
    };
  }, []);

  return overlap;
}
