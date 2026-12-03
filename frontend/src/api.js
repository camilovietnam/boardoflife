// Small API client. All paths are relative so the browser sends same-origin cookies.

let unauthorizedHandler = null;

/** Register a callback fired when a call (other than login/me) returns 401. */
export function onUnauthorized(fn) {
  unauthorizedHandler = fn;
}

export class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

async function errorMessage(res) {
  try {
    const body = await res.json();
    if (body && typeof body.error === 'string') return body.error;
  } catch {
    // body was empty or not JSON
  }
  return '';
}

async function request(path, { method = 'GET', body, notifyUnauthorized = true } = {}) {
  let res;
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'Network error');
  }

  if (res.status === 401 && notifyUnauthorized && unauthorizedHandler) {
    unauthorizedHandler();
  }
  if (!res.ok) throw new ApiError(res.status, await errorMessage(res));
  if (res.status === 204) return null;
  return res.json();
}

/** Resolves to the user, or null when not signed in (401). Throws ApiError otherwise. */
export async function getMe() {
  try {
    return await request('/api/me', { notifyUnauthorized: false });
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return null;
    throw err;
  }
}

export function login(username, password) {
  return request('/api/auth/login', {
    method: 'POST',
    body: { username, password },
    notifyUnauthorized: false,
  });
}

async function requestWithFields(path, opts) {
  let res;
  try {
    res = await fetch(path, {
      method: opts.method,
      credentials: 'same-origin',
      headers: opts.body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
      signal: opts.signal,
    });
  } catch (err) {
    // A cancelled request is not an error the UI should report: let callers ignore it.
    if (err?.name === 'AbortError') throw err;
    throw new ApiError(0, 'Network error');
  }
  if (res.status === 401 && unauthorizedHandler) unauthorizedHandler();
  if (res.ok) return res.status === 204 ? null : res.json();
  let message = '';
  let fields = {};
  let data = {};
  try {
    const body = await res.json();
    if (typeof body?.error === 'string') message = body.error;
    if (body?.fields && typeof body.fields === 'object') fields = body.fields;
    if (body && typeof body === 'object') data = body; // extra keys such as session_count
  } catch {
    // empty or non-JSON body
  }
  const err = new ApiError(res.status, message);
  err.fields = fields;
  err.data = data;
  err.retryAfter = res.headers.get('Retry-After');
  throw err;
}

/**
 * Book metadata search. q is 2..200 chars, limit defaults to 8 (max 20).
 * Pass an AbortSignal to cancel a stale request; an aborted call rejects with
 * an AbortError (check `err.name === 'AbortError'`), not an ApiError.
 * -> { items: [{ external_id, name, author, description, cover_url, published_year }] }
 */
export function lookupBooks(q, { limit = 8, signal } = {}) {
  const params = new URLSearchParams({ q, limit: String(limit) });
  return requestWithFields(`/api/books/lookup?${params}`, { method: 'GET', signal });
}

/** { status, q, page, pageSize } -> { items, page, page_size, total, total_pages, counts } */
export function listBooks({ status, q, page = 1, pageSize = 12 } = {}) {
  const params = new URLSearchParams();
  if (status) params.set('status', status);
  if (q) params.set('q', q);
  params.set('page', String(page));
  params.set('page_size', String(pageSize));
  return requestWithFields(`/api/books?${params}`, { method: 'GET' });
}

export function createBook(book) {
  return requestWithFields('/api/books', { method: 'POST', body: book });
}

export function updateBook(id, book) {
  return requestWithFields(`/api/books/${encodeURIComponent(id)}`, { method: 'PUT', body: book });
}

export function deleteBook(id) {
  return requestWithFields(`/api/books/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** -> { health: 0..10 (0.5 steps), max, last_updated } ; 404 for an unknown section. */
export function getHealthbar(section, { signal } = {}) {
  return requestWithFields(`/api/healthbars/${encodeURIComponent(section)}`, { method: 'GET', signal });
}

/** Not used by the UI yet. */
export function updateHealthbar(section, health) {
  return requestWithFields(`/api/healthbars/${encodeURIComponent(section)}`, { method: 'PUT', body: { health } });
}

/**
 * month is "YYYY-MM". Pass an AbortSignal to cancel a stale request (rejects with AbortError).
 * -> { month, items: [{ id, type: 'weight_training' | 'swimming', date: 'YYYY-MM-DD', created_at }] }
 */
export function listExerciseSessions(month, { signal } = {}) {
  const params = new URLSearchParams({ month });
  return requestWithFields(`/api/exercise-sessions?${params}`, { method: 'GET', signal });
}

/** { type, date } with date = the user's LOCAL "YYYY-MM-DD". -> the created Session (201). */
export function createExerciseSession({ type, date }) {
  return requestWithFields('/api/exercise-sessions', { method: 'POST', body: { type, date } });
}

/**
 * Mindfulness event types.
 * Type: { id, name, kind: 'positive' | 'negative', icon, session_count, created_at }
 * Errors carry err.fields and err.data (e.g. err.data.session_count on a 409).
 * -> { items: [Type] }
 */
export function listMindfulnessTypes({ signal } = {}) {
  return requestWithFields('/api/mindfulness-types', { method: 'GET', signal });
}

/** { name, kind, icon? } -> Type (201) */
export function createMindfulnessType({ name, kind, icon }) {
  return requestWithFields('/api/mindfulness-types', { method: 'POST', body: { name, kind, icon } });
}

/** Full replace: { name, kind, icon } -> Type */
export function updateMindfulnessType(id, { name, kind, icon }) {
  return requestWithFields(`/api/mindfulness-types/${encodeURIComponent(id)}`, { method: 'PUT', body: { name, kind, icon } });
}

/** 204 on success; 409 (with err.data.session_count) when sessions use the type. */
export function deleteMindfulnessType(id) {
  return requestWithFields(`/api/mindfulness-types/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/**
 * month is "YYYY-MM". Pass an AbortSignal to cancel a stale request (rejects with AbortError).
 * -> { month, items: [{ id, type_id, type_name, kind, icon, date, note, created_at }] }
 */
export function listMindfulnessSessions(month, { signal } = {}) {
  const params = new URLSearchParams({ month });
  return requestWithFields(`/api/mindfulness-sessions?${params}`, { method: 'GET', signal });
}

/** { type_id, date, note? } with date = the user's LOCAL "YYYY-MM-DD". -> the created Session (201). */
export function createMindfulnessSession({ type_id, date, note }) {
  const body = { type_id, date };
  if (note) body.note = note;
  return requestWithFields('/api/mindfulness-sessions', { method: 'POST', body });
}

export function logout() {
  return request('/api/auth/logout', { method: 'POST', notifyUnauthorized: false });
}
