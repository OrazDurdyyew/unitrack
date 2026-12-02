import type { Middleware } from 'openapi-fetch';

import { api, setAuthTokenGetter } from '@/shared/api';

const PUBLIC_AUTH_PATHS = ['/auth/login', '/auth/refresh'];

let registered = false;

export function registerSessionInterceptor(getToken: () => string | null): void {
  setAuthTokenGetter(getToken);
  if (registered) return;
  registered = true;

  const authMiddleware: Middleware = {
    onRequest({ request }) {
      const url = new URL(request.url, window.location.origin);
      const isPublicAuth = PUBLIC_AUTH_PATHS.some((path) => url.pathname.endsWith(path));
      if (isPublicAuth) return request;

      const token = getToken();
      if (token) {
        request.headers.set('Authorization', `Bearer ${token}`);
      }
      return request;
    },
  };

  api.use(authMiddleware);
}
