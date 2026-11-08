export type ApiErrorPayload = {
  code: string;
  message: string;
  requestId?: string;
};

export async function apiFetch<T>(
  baseUrl: string,
  path: string,
  init?: RequestInit,
): Promise<T> {
  const response = await fetch(`${baseUrl}${path}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...init?.headers,
    },
  });

  if (!response.ok) {
    const error = (await response.json().catch(() => ({
      code: "request_failed",
      message: response.statusText,
    }))) as ApiErrorPayload;
    throw new Error(`${error.code}: ${error.message}`);
  }

  return (await response.json()) as T;
}
