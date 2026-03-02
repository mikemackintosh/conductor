// Event types matching the Go backend

export type EventType =
  | 'session_start'
  | 'session_end'
  | 'stdin_write'
  | 'stdout_read'
  | 'stderr_read'
  | 'api_request'
  | 'api_response'
  | 'process_start'
  | 'process_exit'
  | 'process_exec'
  | 'error'
  // File system events
  | 'file_open'
  | 'file_read'
  | 'file_write'
  | 'file_delete'
  | 'file_rename'
  // Network events
  | 'net_connect'
  | 'net_socket'
  | 'net_bind'
  | 'net_send'
  | 'net_recv';

export interface Event {
  id: string;
  type: EventType;
  session_id: string;
  timestamp: string;
  data?: unknown;
}

export interface SessionStartData {
  tool: string;
  args: string[];
  working_dir: string;
  env?: Record<string, string>;
}

export interface SessionEndData {
  exit_code: number;
  duration: number; // nanoseconds
}

export interface IOData {
  content: string;
  is_binary: boolean;
  size: number;
}

export interface ProcessData {
  pid: number;
  command: string;
  args?: string[];
  exit_code?: number;
  signal?: string;
}

export interface APIRequestData {
  method: string;
  url: string;
  headers?: Record<string, string>;
  body?: string;
  content_type?: string;
}

export interface APIResponseData {
  status_code: number;
  headers?: Record<string, string>;
  body?: string;
  latency: number;
  tokens_in?: number;
  tokens_out?: number;
}

export interface ErrorData {
  message: string;
  code?: string;
  stack?: string;
}

// File system event data
export interface FileEventData {
  path: string;
  path2?: string; // For rename operations (destination)
  operation: string; // open, read, write, delete, rename
  success: boolean;
  pid?: number;
}

// Network event data
export interface NetworkEventData {
  address?: string;           // Deprecated: use remote_addr
  port?: number;              // Deprecated: use remote_port
  local_addr?: string;        // Local/source IP address
  local_port?: number;        // Local/source port
  remote_addr?: string;       // Remote/destination IP address
  remote_port?: number;       // Remote/destination port
  protocol?: string;          // tcp, udp
  state?: string;             // ESTABLISHED, SYN_SENT, etc.
  operation: string;          // connect, socket, bind, send, recv
  success: boolean;
  pid?: number;
  process_name?: string;      // Name of the process
}

// Process execution event data (from audit)
export interface ProcessExecData {
  path: string;
  args?: string[];
  pid: number;
  ppid?: number;
  uid?: number;
  success: boolean;
}

export interface Session {
  id: string;
  tool: string;
  args: string[];
  start_time: string;
}

// Type guards
export function isIOData(data: unknown): data is IOData {
  return typeof data === 'object' && data !== null && 'content' in data;
}

export function isSessionStartData(data: unknown): data is SessionStartData {
  return typeof data === 'object' && data !== null && 'tool' in data;
}

export function isSessionEndData(data: unknown): data is SessionEndData {
  return typeof data === 'object' && data !== null && 'exit_code' in data && 'duration' in data;
}

export function isProcessData(data: unknown): data is ProcessData {
  return typeof data === 'object' && data !== null && 'pid' in data && 'command' in data;
}

export function isErrorData(data: unknown): data is ErrorData {
  return typeof data === 'object' && data !== null && 'message' in data;
}

export function isAPIRequestData(data: unknown): data is APIRequestData {
  return typeof data === 'object' && data !== null && 'method' in data && 'url' in data;
}

export function isAPIResponseData(data: unknown): data is APIResponseData {
  return typeof data === 'object' && data !== null && 'status_code' in data;
}

export function isFileEventData(data: unknown): data is FileEventData {
  return typeof data === 'object' && data !== null && 'path' in data && 'operation' in data;
}

export function isNetworkEventData(data: unknown): data is NetworkEventData {
  return typeof data === 'object' && data !== null && 'operation' in data && 'success' in data;
}

export function isProcessExecData(data: unknown): data is ProcessExecData {
  return typeof data === 'object' && data !== null && 'path' in data && 'pid' in data && 'success' in data;
}

// Helper to format latency
export function formatLatency(nanoseconds: number): string {
  const ms = nanoseconds / 1_000_000;
  if (ms < 1000) {
    return `${ms.toFixed(0)}ms`;
  }
  return `${(ms / 1000).toFixed(2)}s`;
}

// Helper to extract provider from URL
export function getAPIProvider(url: string): string {
  if (url.includes('anthropic')) return 'Anthropic';
  if (url.includes('openai')) return 'OpenAI';
  if (url.includes('googleapis')) return 'Google';
  return 'Unknown';
}
