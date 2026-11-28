import type { MeResponse, PairResponse } from "../types/device";
import type { ProblemDetails } from "../types/problem";
import { rejectUnsafePathId } from "./pathId";

export type { MeResponse, PairResponse, ProblemDetails };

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

export interface PairRequest {
  readonly code: string;
  readonly device_name: string;
}

export interface CreateProjectRequest {
  readonly name: string;
  readonly root_id: string;
  readonly init_git: boolean;
}

export interface ProjectSummary {
  readonly id: string;
  readonly name: string;
  readonly path: string;
  readonly root_id: string;
}

export interface CreateProjectResponse {
  readonly project: ProjectSummary;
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

function parseCreateProjectResponse(data: unknown): CreateProjectResponse {
  if (!isRecord(data)) {
    throw new Error("Invalid response payload: expected object");
  }
  const project = data["project"];
  if (!isRecord(project)) {
    throw new Error('Invalid response payload: expected object for "project"');
  }
  return {
    project: {
      id: readRequiredString(project, "id"),
      name: readRequiredString(project, "name"),
      path: readRequiredString(project, "path"),
      root_id: readRequiredString(project, "root_id"),
    },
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

export async function createProject(
  request: CreateProjectRequest,
): Promise<CreateProjectResponse> {
  return apiPost("/api/v1/projects", request, parseCreateProjectResponse);
}
