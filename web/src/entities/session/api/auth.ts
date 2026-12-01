import { api, type components } from '@/shared/api';

export type LoginRequest = components['schemas']['LoginRequest'];
export type LoginResponse = components['schemas']['LoginResponse'];
export type MeResponse = components['schemas']['MeResponse'];
export type UserRole = components['schemas']['UserRole'];
export type ProblemDetails = components['schemas']['Problem'];

export class AuthApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message?: string) {
    super(message ?? code);
    this.name = 'AuthApiError';
    this.status = status;
    this.code = code;
  }
}

function extractProblemCode(error: unknown, status: number): string {
  if (
    typeof error === 'object' &&
    error !== null &&
    'code' in error &&
    typeof error.code === 'string' &&
    error.code.length > 0
  ) {
    return error.code;
  }
  if (status === 401) return 'invalid_credentials';
  if (status === 429) return 'rate_limited';
  return 'unexpected_error';
}

export async function loginRequest(body: LoginRequest): Promise<LoginResponse> {
  const { data, error, response } = await api.POST('/auth/login', { body });
  if (data === undefined) {
    const code = extractProblemCode(error, response.status);
    throw new AuthApiError(response.status, code);
  }
  return data;
}

export async function refreshTokenRequest(): Promise<LoginResponse> {
  const { data, error, response } = await api.POST('/auth/refresh');
  if (data === undefined) {
    const code = extractProblemCode(error, response.status);
    throw new AuthApiError(response.status, code);
  }
  return data;
}

export async function logoutRequest(): Promise<void> {
  const { error, response } = await api.POST('/auth/logout');
  if (!response.ok) {
    const code = extractProblemCode(error, response.status);
    throw new AuthApiError(response.status, code);
  }
}

export async function getMeRequest(): Promise<MeResponse> {
  const { data, error, response } = await api.GET('/me');
  if (data === undefined) {
    const code = extractProblemCode(error, response.status);
    throw new AuthApiError(response.status, code);
  }
  return data;
}
