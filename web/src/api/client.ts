export interface ProblemDetails {
  readonly type: string;
  readonly title: string;
  readonly status: number;
  readonly detail: string;
  readonly code: string;
  readonly request_id: string;
}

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

export interface PairResponse {
  readonly device_id: string;
  readonly tailscale_user: string;
}

export interface MeResponse {
  readonly device_id: string;
  readonly tailscale_user: string;
  readonly paired_at: string;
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

export interface ApiPostOptions {
  readonly idempotencyKey?: string;
}

export async function apiGet<T>(
  _path: string,
  _parse: (data: unknown) => T,
): Promise<T> {
  throw new Error("not implemented");
}

export async function apiPost<T>(
  _path: string,
  _body: unknown,
  _parse: (data: unknown) => T,
  _options?: ApiPostOptions,
): Promise<T> {
  throw new Error("not implemented");
}

export async function pairDevice(_request: PairRequest): Promise<PairResponse> {
  throw new Error("not implemented");
}

export async function getMe(): Promise<MeResponse> {
  throw new Error("not implemented");
}

export async function createProject(
  _request: CreateProjectRequest,
): Promise<CreateProjectResponse> {
  throw new Error("not implemented");
}
