import { useCallback, useEffect, useRef, useState } from "react";
import {
  ApiError,
  connectProvider as connectProviderRequest,
  createProject,
  createSession,
  getCapabilities,
  listProjects,
  listSessions,
  rescanCapabilities,
  stopSession,
  type CreateProjectRequest,
} from "../api/client";
import type {
  CapabilitiesResponse,
  ConnectProviderRequest,
  ConnectProviderResponse,
  CreateSessionRequest,
  ProjectRecord,
  SessionRecord,
  StopSessionResponse,
} from "../types/workspace";

export interface WorkspaceData {
  readonly capabilities: CapabilitiesResponse | null;
  readonly projects: readonly ProjectRecord[];
  readonly sessions: readonly SessionRecord[];
  readonly loading: boolean;
  readonly error: string | null;
  readonly addProject: (
    request: CreateProjectRequest,
  ) => Promise<ProjectRecord>;
  readonly startSession: (
    request: CreateSessionRequest,
  ) => Promise<SessionRecord>;
  readonly endSession: (sessionId: string) => Promise<StopSessionResponse>;
  readonly rescan: () => Promise<CapabilitiesResponse>;
  readonly connectProvider: (
    request: ConnectProviderRequest,
  ) => Promise<ConnectProviderResponse>;
  readonly refresh: () => Promise<void>;
}

function formatWorkspaceError(error: unknown): string {
  if (error instanceof ApiError) {
    return error.problem.detail.length > 0
      ? error.problem.detail
      : error.problem.title;
  }
  if (error instanceof Error && error.message.length > 0) {
    return error.message;
  }
  return "Failed to load workspace data.";
}

export function useWorkspaceData(): WorkspaceData {
  const [capabilities, setCapabilities] = useState<CapabilitiesResponse | null>(
    null,
  );
  const [projects, setProjects] = useState<readonly ProjectRecord[]>([]);
  const [sessions, setSessions] = useState<readonly SessionRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const mountedRef = useRef(true);
  const loadedRef = useRef(false);
  const inFlightRef = useRef<Promise<void> | null>(null);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const refresh = useCallback(async (): Promise<void> => {
    if (inFlightRef.current !== null) {
      return inFlightRef.current;
    }

    if (!loadedRef.current && mountedRef.current) {
      setLoading(true);
    }

    const task = (async () => {
      try {
        const [nextCapabilities, projectList, sessionList] = await Promise.all([
          getCapabilities(),
          listProjects(),
          listSessions(),
        ]);
        if (!mountedRef.current) {
          return;
        }
        loadedRef.current = true;
        setCapabilities(nextCapabilities);
        setProjects(projectList.items);
        setSessions(sessionList.items);
        setError(null);
      } catch (err: unknown) {
        if (!mountedRef.current) {
          return;
        }
        setError(formatWorkspaceError(err));
      } finally {
        inFlightRef.current = null;
        if (mountedRef.current) {
          setLoading(false);
        }
      }
    })();

    inFlightRef.current = task;
    return task;
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const addProject = useCallback(
    async (request: CreateProjectRequest): Promise<ProjectRecord> => {
      const response = await createProject(request);
      if (mountedRef.current) {
        setProjects((current) => [
          ...current.filter((item) => item.id !== response.project.id),
          response.project,
        ]);
        setError(null);
      }
      return response.project;
    },
    [],
  );

  const startSession = useCallback(
    async (request: CreateSessionRequest): Promise<SessionRecord> => {
      const response = await createSession(request);
      if (mountedRef.current) {
        setSessions((current) => [
          response.session,
          ...current.filter((item) => item.id !== response.session.id),
        ]);
        setError(null);
      }
      return response.session;
    },
    [],
  );

  const endSession = useCallback(
    async (sessionId: string): Promise<StopSessionResponse> => {
      const response = await stopSession(sessionId);
      if (mountedRef.current) {
        setSessions((current) =>
          current.map((item) =>
            item.id === sessionId ? { ...item, status: response.status } : item,
          ),
        );
        setError(null);
      }
      return response;
    },
    [],
  );

  const rescan = useCallback(async (): Promise<CapabilitiesResponse> => {
    const nextCapabilities = await rescanCapabilities();
    if (mountedRef.current) {
      setCapabilities(nextCapabilities);
      setError(null);
    }
    return nextCapabilities;
  }, []);

  const connectProvider = useCallback(
    async (
      request: ConnectProviderRequest,
    ): Promise<ConnectProviderResponse> => {
      const response = await connectProviderRequest(request);
      if (mountedRef.current) {
        setCapabilities(response.capabilities);
        setError(null);
      }
      return response;
    },
    [],
  );

  return {
    capabilities,
    projects,
    sessions,
    loading,
    error,
    addProject,
    startSession,
    endSession,
    rescan,
    connectProvider,
    refresh,
  };
}
