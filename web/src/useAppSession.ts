import { useCallback, useEffect, useState } from "react";
import { ApiError, getMe } from "./api/client";
import type { ShellSection } from "./pages/HomePage";
import { readPairPath } from "./pages/pairPath";
import type { MeResponse, PairResponse } from "./types/device";

export type AppSessionState =
  | { readonly kind: "checking" }
  | { readonly kind: "pair" }
  | {
      readonly kind: "paired";
      readonly device: PairResponse;
      readonly pairedAt?: string;
    };

export interface UseAppSessionResult {
  readonly session: AppSessionState;
  readonly section: ShellSection;
  readonly selectSection: (next: ShellSection) => void;
  readonly completePairing: (result: PairResponse) => void;
}

const ME_CACHE_TTL_MS = 30_000;

interface MeCacheEntry {
  readonly data: MeResponse;
  readonly expiresAt: number;
}

let meCache: MeCacheEntry | null = null;
let inFlightMe: Promise<MeResponse> | null = null;

function readCachedMe(): Promise<MeResponse> {
  const now = Date.now();
  if (meCache && meCache.expiresAt > now) {
    return Promise.resolve(meCache.data);
  }
  if (!inFlightMe) {
    inFlightMe = getMe()
      .then((data) => {
        meCache = { data, expiresAt: Date.now() + ME_CACHE_TTL_MS };
        return data;
      })
      .finally(() => {
        inFlightMe = null;
      });
  }
  return inFlightMe;
}

function clearMeCache(): void {
  meCache = null;
  inFlightMe = null;
}

function isPairPathname(pathname: string): boolean {
  return readPairPath(pathname) !== null;
}

function sectionFromPathname(pathname: string): ShellSection {
  if (pathname === "/projects") {
    return "projects";
  }
  if (pathname === "/device") {
    return "device";
  }
  return "sessions";
}

function pathnameFromSection(section: ShellSection): string {
  switch (section) {
    case "sessions":
      return "/";
    case "projects":
      return "/projects";
    case "device":
      return "/device";
    default: {
      const _exhaustive: never = section;
      return _exhaustive;
    }
  }
}

export function useAppSession(): UseAppSessionResult {
  const [pathname, setPathname] = useState<string>(() =>
    typeof window === "undefined" ? "/" : window.location.pathname,
  );
  const [session, setSession] = useState<AppSessionState>(() =>
    isPairPathname(pathname) ? { kind: "pair" } : { kind: "checking" },
  );

  useEffect(() => {
    const handlePopState = (): void => {
      const nextPath = window.location.pathname;
      setPathname(nextPath);
      if (isPairPathname(nextPath)) {
        setSession({ kind: "pair" });
      }
    };
    window.addEventListener("popstate", handlePopState);
    return () => {
      window.removeEventListener("popstate", handlePopState);
    };
  }, []);

  useEffect(() => {
    if (isPairPathname(pathname)) {
      setSession({ kind: "pair" });
      return;
    }

    let active = true;
    void readCachedMe()
      .then((me) => {
        if (!active) {
          return;
        }
        setSession({
          kind: "paired",
          device: {
            device_id: me.device_id,
            tailscale_user: me.tailscale_user,
          },
          pairedAt: me.paired_at,
        });
      })
      .catch((error: unknown) => {
        if (!active) {
          return;
        }
        if (error instanceof ApiError && error.status === 401) {
          clearMeCache();
          setSession({ kind: "pair" });
        }
      });

    return () => {
      active = false;
    };
  }, [pathname]);

  const selectSection = useCallback((next: ShellSection) => {
    const nextPath = pathnameFromSection(next);
    if (window.location.pathname !== nextPath) {
      window.history.pushState({}, "", nextPath);
    }
    setPathname(nextPath);
  }, []);

  const completePairing = useCallback((result: PairResponse) => {
    clearMeCache();
    window.history.replaceState({}, "", "/");
    setPathname("/");
    setSession({ kind: "paired", device: result });
  }, []);

  return {
    session,
    section: sectionFromPathname(pathname),
    selectSection,
    completePairing,
  };
}
