// Typed client for the HTTP API described in SPEC section 10.

export type Cell = string | number | boolean | null;

export interface ColumnInfo { name: string; type: string; }
export interface TableInfo { name: string; rows: number; columns: ColumnInfo[]; }
export interface MeasureInfo { table: string; name: string; expression: string; }
export interface ModelInfo {
  name: string;
  tables: TableInfo[];
  measures: MeasureInfo[];
  dateTable?: string;
}

export interface Filter { column: string; values: Cell[]; }
export interface QueryRequest { evaluate: string; groupBy?: string[]; filters?: Filter[]; }
export interface QueryResponse { columns: string[]; rows: Cell[][]; elapsedMs: number; }

export class ApiError extends Error {
  constructor(public code: string, message: string) {
    super(message);
  }
}

async function call<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, init);
  const body = await res.json();
  if (!res.ok) {
    const err = body && body.error ? body.error : { code: "HTTP", message: res.statusText };
    throw new ApiError(err.code, err.message);
  }
  return body as T;
}

export function fetchModel(): Promise<ModelInfo> {
  return call<ModelInfo>("/api/model");
}

export function runQuery(req: QueryRequest): Promise<QueryResponse> {
  return call<QueryResponse>("/api/query", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
  });
}
