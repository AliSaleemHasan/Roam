import type { MeResponse, PairResponse } from "../types/device";
import type { ProblemDetails } from "../types/problem";
import type {
  CapabilitiesResponse,
  CapabilityAgent,
  CapabilityProvider,
  ConnectProviderRequest,
  ConnectProviderResponse,
  CreateSessionRequest,
  CreateSessionResponse,
  PendingPermission,
  ProjectListResponse,
  ProjectRecord,
  SessionCheckpoint,
  SessionDetailResponse,
  SessionListResponse,
  SessionRecord,
  StopSessionResponse,
} from "../types/workspace";
import { rejectUnsafePathId } from "./pathId";

export type {
  CapabilitiesResponse,
  CapabilityAgent,
  CapabilityProvider,
  ConnectProviderRequest,
  ConnectProviderResponse,
  CreateSessionRequest,
  CreateSessionResponse,
  MeResponse,
  PairResponse,
  PendingPermission,
  ProblemDetails,
  ProjectListResponse,
  ProjectRecord,
  SessionCheckpoint,
  SessionDetailResponse,
  SessionListResponse,
  SessionRecord,
  StopSessionResponse,
};

export class ApiError extends Error {
  readonly problem: ProblemDetails;
  readonly status: number;
  readonly code: string;
  readonly requestId: string;

  constructor(problem: ProblemDetails) {
    super(problem.detail || problem.title);
    this.name = "ApiError";
    this.problem = problem;
    this.status = problem.status;
    this.code = problem.code;
    this.requestId = problem.request_id;
  }
}

export function formatApiError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.problem.detail.length > 0
      ? error.problem.detail
      : error.problem.title;
  }
  if (error instanceof Error && error.message.length > 0) {
    return error.message;
  }
  return fallback;
}

export interface PairRequest {
  readonly code: string;
  readonly device_name: string;
}

export interface CreateProjectRequest {
  readonly name: string;
  readonly path?: string;
  readonly root_id?: string;
  readonly init_git?: boolean;
  readonly create_dir?: boolean;
}

export type ProjectSummary = ProjectRecord;

export interface CreateProjectResponse {
  readonly project: ProjectRecord;
}

export interface AcceptedInput {
  readonly acceptedEventId: number;
}

export interface ApiPostOptions {
  readonly idempotencyKey?: string;
}

export interface ApiPostFormOptions {
  readonly idempotencyKey?: string;
  readonly signal?: AbortSignal;
}

const ACCEPT_HEADER = "application/json, application/problem+json";

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function readRequiredString(
  record: Record<string, unknown>,
  field: string,
): string {
  const value = record[field];
  if (typeof value !== "string" || value.length === 0) {
    throw new Error(
      `Invalid response payload: expected non-empty string for "${field}"`,
    );
  }
  return value;
}

function readPresentString(
  record: Record<string, unknown>,
  field: string,
): string {
  const value = record[field];
  if (typeof value !== "string") {
    throw new Error(
      `Invalid response payload: expected string for "${field}"`,
    );
  }
  return value;
}

function readOptionalString(
  record: Record<string, unknown>,
  field: string,
): string | undefined {
  const value = record[field];
  return typeof value === "string" ? value : undefined;
}

function readOptionalNumber(
  record: Record<string, unknown>,
  field: string,
): number | undefined {
  const value = record[field];
  return typeof value === "number" && Number.isFinite(value)
    ? value
    : undefined;
}

function readOptionalBoolean(
  record: Record<string, unknown>,
  field: string,
): boolean | undefined {
  const value = record[field];
  return typeof value === "boolean" ? value : undefined;
}

function readOptionalStringArray(
  record: Record<string, unknown>,
  field: string,
): readonly string[] {
  const value = record[field];
  if (value === undefined || value === null) {
    return [];
  }
  if (!Array.isArray(value)) {
    throw new Error(
      `Invalid response payload: expected string array for "${field}"`,
    );
  }
  const items: string[] = [];
  for (const entry of value) {
    if (typeof entry !== "string") {
      throw new Error(
        `Invalid response payload: expected string element in "${field}"`,
      );
    }
    items.push(entry);
  }
  return items;
}

function readRequiredArray(
  record: Record<string, unknown>,
  field: string,
): readonly unknown[] {
  const value = record[field];
  if (!Array.isArray(value)) {
    throw new Error(`Invalid response payload: expected array for "${field}"`);
  }
  return value;
}

function readRequiredInteger(
  record: Record<string, unknown>,
  field: string,
): number {
  const value = record[field];
  if (typeof value !== "number" || !Number.isInteger(value)) {
    throw new Error(
      `Invalid response payload: expected integer for "${field}"`,
    );
  }
  return value;
}

function generateUuidV4(): string {
  if (
    typeof globalThis.crypto !== "undefined" &&
    typeof globalThis.crypto.randomUUID === "function"
  ) {
    return globalThis.crypto.randomUUID();
  }

  const bytes = new Uint8Array(16);
  if (
    typeof globalThis.crypto !== "undefined" &&
    typeof globalThis.crypto.getRandomValues === "function"
  ) {
    globalThis.crypto.getRandomValues(bytes);
  } else {
    for (let index = 0; index < bytes.length; index += 1) {
      bytes[index] = Math.floor(Math.random() * 256);
    }
  }

  const byte6 = bytes[6] ?? 0;
  const byte8 = bytes[8] ?? 0;
  bytes[6] = (byte6 & 0x0f) | 0x40;
  bytes[8] = (byte8 & 0x3f) | 0x80;

  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0"));
  return [
    hex.slice(0, 4).join(""),
    hex.slice(4, 6).join(""),
    hex.slice(6, 8).join(""),
    hex.slice(8, 10).join(""),
    hex.slice(10, 16).join(""),
  ].join("-");
}

async function decodeProblemDetails(
  response: Response,
): Promise<ProblemDetails> {
  const fallbackTitle = response.statusText || "Request failed";
  const fallback: ProblemDetails = {
    type: "about:blank",
    title: fallbackTitle,
    status: response.status,
    detail: `Request failed with status ${response.status}.`,
    code: `HTTP_${response.status}`,
    request_id: "",
  };

  const contentType = response.headers.get("Content-Type")?.toLowerCase() ?? "";
  if (
    !contentType.includes("application/problem+json") &&
    !contentType.includes("application/json")
  ) {
    return fallback;
  }

  let parsed: unknown;
  try {
    parsed = await response.json();
  } catch {
    return fallback;
  }

  if (!isRecord(parsed)) {
    return fallback;
  }

  return {
    type: readOptionalString(parsed, "type") ?? fallback.type,
    title: readOptionalString(parsed, "title") ?? fallback.title,
    status: readOptionalNumber(parsed, "status") ?? fallback.status,
    detail: readOptionalString(parsed, "detail") ?? fallback.detail,
    code: readOptionalString(parsed, "code") ?? fallback.code,
    request_id: readOptionalString(parsed, "request_id") ?? fallback.request_id,
  };
}

async function parseJsonPayload<T>(
  response: Response,
  parse: (data: unknown) => T,
): Promise<T> {
  let payload: unknown;
  try {
    payload = await response.json();
  } catch {
    throw new Error("Malformed response payload: invalid JSON");
  }
  return parse(payload);
}

function parsePairResponse(data: unknown): PairResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    device_id: readRequiredString(data, "device_id"),
    tailscale_user: readRequiredString(data, "tailscale_user"),
  };
}

const UNIX_SECONDS_ABS_LIMIT = 1e11;

function readTimestampIso(
  record: Record<string, unknown>,
  field: string,
): string {
  const value = record[field];
  if (typeof value === "string" && value.length > 0) {
    return value;
  }
  if (typeof value === "number" && Number.isFinite(value)) {
    const millis =
      Math.abs(value) < UNIX_SECONDS_ABS_LIMIT ? value * 1000 : value;
    const date = new Date(millis);
    if (!Number.isNaN(date.getTime())) {
      return date.toISOString();
    }
  }
  throw new Error(
    `Invalid response payload: expected non-empty string or finite timestamp for "${field}"`,
  );
}

function parseMeResponse(data: unknown): MeResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    device_id: readRequiredString(data, "device_id"),
    tailscale_user: readRequiredString(data, "tailscale_user"),
    paired_at: readTimestampIso(data, "paired_at"),
  };
}

export function parseAcceptedInput(data: unknown): AcceptedInput {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  const eventId = data["accepted_event_id"];
  if (typeof eventId !== "number" || !Number.isInteger(eventId)) {
    throw new Error(
      'Invalid response payload: expected integer for "accepted_event_id"',
    );
  }
  return { acceptedEventId: eventId };
}

export function sessionInputPath(sessionId: string): string {
  rejectUnsafePathId(sessionId, () => new Error("Invalid session id"));
  return `/api/v1/sessions/${sessionId}/input`;
}

function parseCapabilityAgent(data: unknown): CapabilityAgent {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected agent object");
  }
  const protocol = readOptionalString(data, "protocol");
  const command = readOptionalString(data, "command");
  return {
    id: readRequiredString(data, "id"),
    ...(protocol !== undefined ? { protocol } : {}),
    ...(command !== undefined ? { command } : {}),
    supports_audio: readOptionalBoolean(data, "supports_audio") ?? false,
    models: readOptionalStringArray(data, "models"),
  };
}

function parseCapabilityProvider(data: unknown): CapabilityProvider {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected provider object");
  }
  const baseUrl = readOptionalString(data, "base_url");
  return {
    id: readRequiredString(data, "id"),
    ...(baseUrl !== undefined ? { base_url: baseUrl } : {}),
    models: readOptionalStringArray(data, "models"),
  };
}

function parseCapabilitiesResponse(data: unknown): CapabilitiesResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    agents: readRequiredArray(data, "agents").map(parseCapabilityAgent),
    providers: readRequiredArray(data, "providers").map(
      parseCapabilityProvider,
    ),
    workspace_roots: readOptionalStringArray(data, "workspace_roots"),
  };
}

function parseConnectProviderResponse(data: unknown): ConnectProviderResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    provider: parseCapabilityProvider(data["provider"]),
    capabilities: parseCapabilitiesResponse(data["capabilities"]),
  };
}

function parseProjectRecord(data: unknown): ProjectRecord {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected project object");
  }
  const rootId = readOptionalString(data, "root_id");
  const vcsType = readOptionalString(data, "vcs_type");
  const updatedAt = readOptionalNumber(data, "updated_at");
  return {
    id: readRequiredString(data, "id"),
    name: readRequiredString(data, "name"),
    path: readRequiredString(data, "path"),
    ...(rootId !== undefined ? { root_id: rootId } : {}),
    ...(vcsType !== undefined ? { vcs_type: vcsType } : {}),
    ...(updatedAt !== undefined ? { updated_at: updatedAt } : {}),
  };
}

function parseProjectListResponse(data: unknown): ProjectListResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    items: readRequiredArray(data, "items").map(parseProjectRecord),
    next_cursor: readOptionalString(data, "next_cursor") ?? "",
  };
}

function parseCreateProjectResponse(data: unknown): CreateProjectResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    project: parseProjectRecord(data["project"]),
  };
}

function parseSessionRecord(data: unknown): SessionRecord {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected session object");
  }
  const worktreePath = readOptionalString(data, "worktree_path");
  const branch = readOptionalString(data, "branch");
  const nativeSessionId = readOptionalString(data, "native_session_id");
  const updatedAt = readOptionalNumber(data, "updated_at");
  return {
    id: readRequiredString(data, "id"),
    project_id: readRequiredString(data, "project_id"),
    agent_id: readRequiredString(data, "agent_id"),
    model_id: readRequiredString(data, "model_id"),
    status: readRequiredString(data, "status"),
    ...(worktreePath !== undefined ? { worktree_path: worktreePath } : {}),
    ...(branch !== undefined ? { branch } : {}),
    ...(nativeSessionId !== undefined
      ? { native_session_id: nativeSessionId }
      : {}),
    ...(updatedAt !== undefined ? { updated_at: updatedAt } : {}),
  };
}

function parseSessionListResponse(data: unknown): SessionListResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    items: readRequiredArray(data, "items").map(parseSessionRecord),
    next_cursor: readOptionalString(data, "next_cursor") ?? "",
  };
}

function parseCreateSessionResponse(data: unknown): CreateSessionResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    session: parseSessionRecord(data["session"]),
  };
}

function parseSessionCheckpoint(data: unknown): SessionCheckpoint {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected checkpoint object");
  }
  const sessionId = readOptionalString(data, "session_id");
  const nativeSessionId = readOptionalString(data, "native_session_id");
  const summaryBrief = readOptionalString(data, "summary_brief");
  const gitHeadSha = readOptionalString(data, "git_head_sha");
  const failureReason = readOptionalString(data, "failure_reason");
  const createdAt = readOptionalNumber(data, "created_at");
  return {
    id: readRequiredString(data, "id"),
    step_index: readRequiredInteger(data, "step_index"),
    ...(sessionId !== undefined ? { session_id: sessionId } : {}),
    ...(nativeSessionId !== undefined
      ? { native_session_id: nativeSessionId }
      : {}),
    ...(summaryBrief !== undefined ? { summary_brief: summaryBrief } : {}),
    ...(gitHeadSha !== undefined ? { git_head_sha: gitHeadSha } : {}),
    ...(failureReason !== undefined ? { failure_reason: failureReason } : {}),
    ...(createdAt !== undefined ? { created_at: createdAt } : {}),
  };
}

function parsePendingPermission(data: unknown): PendingPermission {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected permission object");
  }
  const toolName = readOptionalString(data, "tool_name");
  return {
    id: readRequiredString(data, "id"),
    ...(toolName !== undefined ? { tool_name: toolName } : {}),
    status: readRequiredString(data, "status"),
  };
}

function parseSessionDetailResponse(data: unknown): SessionDetailResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  const rawCheckpoint = data["latest_checkpoint"];
  const latestCheckpoint =
    rawCheckpoint === null || rawCheckpoint === undefined
      ? null
      : parseSessionCheckpoint(rawCheckpoint);
  const rawPermissions = data["pending_permissions"];
  const pendingPermissions =
    rawPermissions === null || rawPermissions === undefined
      ? []
      : readRequiredArray(data, "pending_permissions").map(
          parsePendingPermission,
        );
  return {
    session: parseSessionRecord(data["session"]),
    latest_checkpoint: latestCheckpoint,
    pending_permissions: pendingPermissions,
  };
}

function parseStopSessionResponse(data: unknown): StopSessionResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  return {
    session_id: readRequiredString(data, "session_id"),
    status: readRequiredString(data, "status"),
    checkpoint_id: readPresentString(data, "checkpoint_id"),
  };
}

export async function apiGet<T>(
  path: string,
  parse: (data: unknown) => T,
): Promise<T> {
  const response = await fetch(path, {
    method: "GET",
    credentials: "same-origin",
    headers: {
      Accept: ACCEPT_HEADER,
    },
  });

  if (!response.ok) {
    throw new ApiError(await decodeProblemDetails(response));
  }

  return parseJsonPayload(response, parse);
}

export async function apiPost<T>(
  path: string,
  body: unknown,
  parse: (data: unknown) => T,
  options?: ApiPostOptions,
): Promise<T> {
  const idempotencyKey = options?.idempotencyKey ?? generateUuidV4();
  const response = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    headers: {
      Accept: ACCEPT_HEADER,
      "Content-Type": "application/json",
      "Idempotency-Key": idempotencyKey,
    },
    body: JSON.stringify(body),
  });

  if (!response.ok) {
    throw new ApiError(await decodeProblemDetails(response));
  }

  return parseJsonPayload(response, parse);
}

export async function apiPostForm<T>(
  path: string,
  body: FormData,
  parse: (data: unknown) => T,
  options?: ApiPostFormOptions,
): Promise<T> {
  const idempotencyKey = options?.idempotencyKey ?? generateUuidV4();
  const response = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    headers: {
      Accept: ACCEPT_HEADER,
      "Idempotency-Key": idempotencyKey,
    },
    body,
    signal: options?.signal,
  });

  if (!response.ok) {
    throw new ApiError(await decodeProblemDetails(response));
  }

  return parseJsonPayload(response, parse);
}

export async function pairDevice(request: PairRequest): Promise<PairResponse> {
  return apiPost("/api/v1/pair", request, parsePairResponse);
}

export async function getMe(): Promise<MeResponse> {
  return apiGet("/api/v1/me", parseMeResponse);
}

export async function getCapabilities(): Promise<CapabilitiesResponse> {
  return apiGet("/api/v1/capabilities", parseCapabilitiesResponse);
}

export async function rescanCapabilities(): Promise<CapabilitiesResponse> {
  return apiPost("/api/v1/capabilities/rescan", {}, parseCapabilitiesResponse);
}

export async function connectProvider(
  request: ConnectProviderRequest,
): Promise<ConnectProviderResponse> {
  return apiPost("/api/v1/providers", request, parseConnectProviderResponse);
}

export async function listProjects(): Promise<ProjectListResponse> {
  return apiGet("/api/v1/projects", parseProjectListResponse);
}

export async function createProject(
  request: CreateProjectRequest,
): Promise<CreateProjectResponse> {
  return apiPost("/api/v1/projects", request, parseCreateProjectResponse);
}

export async function listSessions(
  projectId?: string,
): Promise<SessionListResponse> {
  const path =
    projectId !== undefined && projectId.length > 0
      ? `/api/v1/sessions?project_id=${encodeURIComponent(projectId)}`
      : "/api/v1/sessions";
  return apiGet(path, parseSessionListResponse);
}

export async function createSession(
  request: CreateSessionRequest,
): Promise<CreateSessionResponse> {
  return apiPost("/api/v1/sessions", request, parseCreateSessionResponse);
}

export async function getSession(id: string): Promise<SessionDetailResponse> {
  rejectUnsafePathId(id, () => new Error("Invalid session id"));
  return apiGet(`/api/v1/sessions/${id}`, parseSessionDetailResponse);
}

export async function stopSession(id: string): Promise<StopSessionResponse> {
  rejectUnsafePathId(id, () => new Error("Invalid session id"));
  return apiPost(`/api/v1/sessions/${id}/stop`, {}, parseStopSessionResponse);
}

export async function deleteSession(id: string): Promise<void> {
  rejectUnsafePathId(id, () => new Error("Invalid session id"));
  const response = await fetch(`/api/v1/sessions/${id}`, {
    method: "DELETE",
    credentials: "same-origin",
    headers: {
      Accept: ACCEPT_HEADER,
    },
  });
  if (!response.ok) {
    throw new ApiError(await decodeProblemDetails(response));
  }
}
