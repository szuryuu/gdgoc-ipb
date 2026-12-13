export class ApiError extends Error {
  constructor(code, message, { status = 0, retryable = false, field = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.retryable = retryable;
    this.field = field;
  }
}
