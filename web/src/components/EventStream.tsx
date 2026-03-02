import { useMemo, useState } from 'react';
import type { Event, EventType } from '../types/events';
import {
  isIOData,
  isSessionStartData,
  isSessionEndData,
  isProcessData,
  isErrorData,
  isAPIRequestData,
  isAPIResponseData,
  isFileEventData,
  isProcessExecData,
  getAPIProvider,
  formatLatency,
} from '../types/events';
import {
  IconArrowRight,
  IconClock,
  IconCloud,
  IconAlertCircle,
  IconChevronDown,
  IconChevronRight,
  IconFile,
  IconGlobe,
  IconCpu,
} from './ui/Icons';

interface EventStreamProps {
  events: Event[];
  selectedSession: string | null;
}

const eventTypeConfig: Record<EventType, { label: string; color: string; bgColor: string }> = {
  session_start: { label: 'Session Start', color: 'text-accent', bgColor: 'bg-accent/10' },
  session_end: { label: 'Session End', color: 'text-error', bgColor: 'bg-error/10' },
  stdin_write: { label: 'Stdin', color: 'text-info', bgColor: 'bg-info/10' },
  stdout_read: { label: 'Stdout', color: 'text-accent', bgColor: 'bg-accent/10' },
  stderr_read: { label: 'Stderr', color: 'text-warning', bgColor: 'bg-warning/10' },
  api_request: { label: 'API Request', color: 'text-info', bgColor: 'bg-info/10' },
  api_response: { label: 'API Response', color: 'text-accent', bgColor: 'bg-accent/10' },
  process_start: { label: 'Process Start', color: 'text-accent', bgColor: 'bg-accent/10' },
  process_exit: { label: 'Process Exit', color: 'text-warning', bgColor: 'bg-warning/10' },
  process_exec: { label: 'Exec', color: 'text-info', bgColor: 'bg-info/10' },
  error: { label: 'Error', color: 'text-error', bgColor: 'bg-error/10' },
  // File system events
  file_open: { label: 'File Open', color: 'text-[var(--text-secondary)]', bgColor: 'bg-[var(--bg-tertiary)]' },
  file_read: { label: 'File Read', color: 'text-[var(--text-secondary)]', bgColor: 'bg-[var(--bg-tertiary)]' },
  file_write: { label: 'File Write', color: 'text-warning', bgColor: 'bg-warning/10' },
  file_delete: { label: 'File Delete', color: 'text-error', bgColor: 'bg-error/10' },
  file_rename: { label: 'File Rename', color: 'text-info', bgColor: 'bg-info/10' },
  // Network events
  net_connect: { label: 'Net Connect', color: 'text-info', bgColor: 'bg-info/10' },
  net_socket: { label: 'Socket', color: 'text-[var(--text-secondary)]', bgColor: 'bg-[var(--bg-tertiary)]' },
  net_bind: { label: 'Net Bind', color: 'text-warning', bgColor: 'bg-warning/10' },
  net_send: { label: 'Net Send', color: 'text-accent', bgColor: 'bg-accent/10' },
  net_recv: { label: 'Net Recv', color: 'text-accent', bgColor: 'bg-accent/10' },
};

function formatTimestamp(timestamp: string): string {
  const date = new Date(timestamp);
  return date.toLocaleTimeString('en-US', {
    hour12: false,
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    fractionalSecondDigits: 3,
  });
}

function formatDuration(nanoseconds: number): string {
  const ms = nanoseconds / 1_000_000;
  if (ms < 1000) {
    return `${ms.toFixed(0)}ms`;
  }
  const seconds = ms / 1000;
  if (seconds < 60) {
    return `${seconds.toFixed(1)}s`;
  }
  const minutes = Math.floor(seconds / 60);
  const remainingSeconds = seconds % 60;
  return `${minutes}m ${remainingSeconds.toFixed(0)}s`;
}

// Truncate to first N lines
function truncateToLines(text: string, maxLines: number = 3): { preview: string; isTruncated: boolean; totalLines: number } {
  const lines = text.trim().split('\n');
  const totalLines = lines.length;

  if (totalLines <= maxLines) {
    return { preview: text.trim(), isTruncated: false, totalLines };
  }

  return {
    preview: lines.slice(0, maxLines).join('\n'),
    isTruncated: true,
    totalLines
  };
}

interface ExpandableContentProps {
  content: string;
  isJson?: boolean;
  previewLines?: number;
}

function ExpandableContent({ content, isJson, previewLines = 3 }: ExpandableContentProps) {
  const [expanded, setExpanded] = useState(false);

  let displayContent = content;
  if (isJson) {
    try {
      const parsed = JSON.parse(content);
      displayContent = JSON.stringify(parsed, null, 2);
    } catch {
      // Not valid JSON, use as-is
    }
  }

  const { preview, isTruncated, totalLines } = truncateToLines(displayContent, previewLines);
  const showContent = expanded ? displayContent : preview;

  return (
    <div className="mt-3">
      <pre className="code-block text-[var(--text-secondary)] whitespace-pre-wrap break-words">
        {showContent}
      </pre>
      {isTruncated && (
        <button
          onClick={() => setExpanded(!expanded)}
          className="mt-2 flex items-center gap-1.5 text-xs text-accent hover:text-accent-hover transition-colors"
        >
          {expanded ? (
            <>
              <IconChevronDown className="w-3.5 h-3.5" />
              <span>Show less</span>
            </>
          ) : (
            <>
              <IconChevronRight className="w-3.5 h-3.5" />
              <span>Show more ({totalLines - previewLines} more lines)</span>
            </>
          )}
        </button>
      )}
    </div>
  );
}

function EventDetails({ event }: { event: Event }) {
  const data = event.data;

  // Check network events FIRST based on event type to avoid type guard confusion
  // Network events have event.type starting with 'net_' and should use NetworkEventData rendering
  if (event.type.startsWith('net_') && data && typeof data === 'object') {
    // Cast to NetworkEventData for network events
    const netData = data as {
      address?: string;
      port?: number;
      local_addr?: string;
      local_port?: number;
      remote_addr?: string;
      remote_port?: number;
      protocol?: string;
      state?: string;
      operation?: string;
      success?: boolean;
      pid?: number;
      process_name?: string;
    };

    // Use new fields if available, fall back to legacy fields
    const remoteAddr = netData.remote_addr || netData.address;
    const remotePort = netData.remote_port || netData.port;
    const localAddr = netData.local_addr;
    const localPort = netData.local_port;

    return (
      <div className="mt-3 space-y-2">
        <div className="flex items-center gap-3 flex-wrap text-sm">
          <IconGlobe className="w-4 h-4 text-[var(--text-tertiary)]" />

          {/* Source (local) */}
          {(localAddr || localPort) && (
            <div className="flex items-center gap-1">
              <span className="text-[var(--text-tertiary)] text-xs">src:</span>
              <code className="text-[var(--text-secondary)] font-mono text-xs bg-[var(--bg-tertiary)] px-1.5 py-0.5 rounded">
                {localAddr || '*'}:{localPort || '*'}
              </code>
            </div>
          )}

          {/* Arrow */}
          {(localAddr || localPort) && (remoteAddr || remotePort) && (
            <IconArrowRight className="w-3 h-3 text-[var(--text-tertiary)]" />
          )}

          {/* Destination (remote) */}
          {(remoteAddr || remotePort) && (
            <div className="flex items-center gap-1">
              <span className="text-[var(--text-tertiary)] text-xs">dst:</span>
              <code className="text-info font-mono text-xs bg-info/10 px-1.5 py-0.5 rounded">
                {remoteAddr || '*'}:{remotePort || '*'}
              </code>
            </div>
          )}

          {/* Protocol badge */}
          {netData.protocol && (
            <span className="badge badge-neutral uppercase">{netData.protocol}</span>
          )}

          {/* State badge */}
          {netData.state && (
            <span className="badge badge-info">{netData.state}</span>
          )}

          {/* Success/failure badge */}
          {netData.success !== undefined && (
            <span className={`badge ${netData.success ? 'badge-success' : 'badge-error'}`}>
              {netData.success ? 'success' : 'failed'}
            </span>
          )}
        </div>

        {/* Process info row */}
        {(netData.process_name || netData.pid) && (
          <div className="flex items-center gap-3 text-xs text-[var(--text-tertiary)] pl-7">
            {netData.process_name && (
              <span>
                <span className="opacity-70">process:</span>{' '}
                <span className="text-[var(--text-secondary)] font-mono">{netData.process_name}</span>
              </span>
            )}
            {netData.pid && (
              <span>
                <span className="opacity-70">pid:</span>{' '}
                <span className="text-[var(--text-secondary)] font-mono">{netData.pid}</span>
              </span>
            )}
          </div>
        )}
      </div>
    );
  }

  if (isAPIRequestData(data)) {
    const provider = getAPIProvider(data.url);
    return (
      <div className="mt-3 space-y-3">
        <div className="flex items-center gap-2 flex-wrap">
          <span className="badge badge-info font-mono">
            {data.method}
          </span>
          <span className="text-sm text-[var(--text-secondary)] truncate flex-1" title={data.url}>
            {data.url}
          </span>
          <span className="badge badge-neutral">
            {provider}
          </span>
        </div>
        {data.body && <ExpandableContent content={data.body} isJson />}
      </div>
    );
  }

  if (isAPIResponseData(data)) {
    const statusBadge =
      data.status_code < 300
        ? 'badge-success'
        : data.status_code < 400
        ? 'badge-warning'
        : 'badge-error';

    return (
      <div className="mt-3 space-y-3">
        <div className="flex items-center gap-3 flex-wrap text-sm">
          <span className={`badge ${statusBadge} font-mono`}>{data.status_code}</span>
          <div className="flex items-center gap-1.5 text-[var(--text-secondary)]">
            <IconClock className="w-3.5 h-3.5" />
            <span>{formatLatency(data.latency)}</span>
          </div>
          {(data.tokens_in || data.tokens_out) && (
            <div className="flex items-center gap-1.5 text-[var(--text-secondary)]">
              <span className="text-[var(--text-tertiary)]">Tokens:</span>
              <span className="text-info font-mono">{data.tokens_in || 0}</span>
              <IconArrowRight className="w-3 h-3 text-[var(--text-tertiary)]" />
              <span className="text-accent font-mono">{data.tokens_out || 0}</span>
            </div>
          )}
        </div>
        {data.body && <ExpandableContent content={data.body} isJson />}
      </div>
    );
  }

  if (isIOData(data)) {
    // Skip rendering if content is empty or just whitespace
    const trimmed = data.content.trim();
    if (!trimmed) {
      return null;
    }
    return <ExpandableContent content={trimmed} />;
  }

  if (isSessionStartData(data)) {
    return (
      <div className="mt-3 flex items-center gap-4 flex-wrap text-sm">
        <div className="flex items-center gap-1.5">
          <span className="text-[var(--text-tertiary)]">Tool:</span>
          <span className="text-[var(--text-primary)] font-medium">{data.tool}</span>
        </div>
        {data.args.length > 0 && (
          <div className="flex items-center gap-1.5">
            <span className="text-[var(--text-tertiary)]">Args:</span>
            <code className="text-[var(--text-secondary)] font-mono text-xs bg-[var(--bg-tertiary)] px-1.5 py-0.5 rounded">
              {data.args.join(' ')}
            </code>
          </div>
        )}
        <div className="flex items-center gap-1.5">
          <span className="text-[var(--text-tertiary)]">Dir:</span>
          <span className="text-[var(--text-secondary)] font-mono text-xs">{data.working_dir}</span>
        </div>
      </div>
    );
  }

  if (isSessionEndData(data)) {
    return (
      <div className="mt-3 flex items-center gap-4 flex-wrap text-sm">
        <div className="flex items-center gap-1.5">
          <span className="text-[var(--text-tertiary)]">Exit Code:</span>
          <span className={`font-mono font-medium ${data.exit_code === 0 ? 'text-accent' : 'text-error'}`}>
            {data.exit_code}
          </span>
        </div>
        <div className="flex items-center gap-1.5">
          <IconClock className="w-3.5 h-3.5 text-[var(--text-tertiary)]" />
          <span className="text-[var(--text-secondary)]">{formatDuration(data.duration)}</span>
        </div>
      </div>
    );
  }

  if (isProcessData(data)) {
    return (
      <div className="mt-3 flex items-center gap-4 flex-wrap text-sm">
        <div className="flex items-center gap-1.5">
          <span className="text-[var(--text-tertiary)]">PID:</span>
          <span className="text-[var(--text-primary)] font-mono">{data.pid}</span>
        </div>
        <div className="flex items-center gap-1.5">
          <span className="text-[var(--text-tertiary)]">Command:</span>
          <code className="text-[var(--text-secondary)] font-mono text-xs">{data.command}</code>
        </div>
        {data.exit_code !== undefined && (
          <div className="flex items-center gap-1.5">
            <span className="text-[var(--text-tertiary)]">Exit:</span>
            <span className={`font-mono ${data.exit_code === 0 ? 'text-accent' : 'text-error'}`}>
              {data.exit_code}
            </span>
          </div>
        )}
      </div>
    );
  }

  if (isErrorData(data)) {
    return (
      <div className="mt-3 p-3 bg-error/10 border border-error/20 rounded-md">
        <div className="flex items-start gap-2">
          <IconAlertCircle className="w-4 h-4 text-error flex-shrink-0 mt-0.5" />
          <div>
            <p className="text-sm text-error">{data.message}</p>
            {data.code && (
              <span className="text-xs text-error/70 font-mono mt-1">Code: {data.code}</span>
            )}
          </div>
        </div>
      </div>
    );
  }

  if (isFileEventData(data)) {
    return (
      <div className="mt-3 flex items-center gap-3 flex-wrap text-sm">
        <div className="flex items-center gap-2">
          <IconFile className="w-4 h-4 text-[var(--text-tertiary)]" />
          <code className="text-[var(--text-secondary)] font-mono text-xs bg-[var(--bg-tertiary)] px-1.5 py-0.5 rounded">
            {data.path}
          </code>
        </div>
        {data.path2 && (
          <>
            <IconArrowRight className="w-3 h-3 text-[var(--text-tertiary)]" />
            <code className="text-[var(--text-secondary)] font-mono text-xs bg-[var(--bg-tertiary)] px-1.5 py-0.5 rounded">
              {data.path2}
            </code>
          </>
        )}
        <span className={`badge ${data.success ? 'badge-success' : 'badge-error'}`}>
          {data.success ? 'success' : 'failed'}
        </span>
      </div>
    );
  }

  if (isProcessExecData(data)) {
    return (
      <div className="mt-3 flex items-center gap-4 flex-wrap text-sm">
        <div className="flex items-center gap-2">
          <IconCpu className="w-4 h-4 text-[var(--text-tertiary)]" />
          <code className="text-[var(--text-secondary)] font-mono text-xs bg-[var(--bg-tertiary)] px-1.5 py-0.5 rounded">
            {data.path}
          </code>
        </div>
        <div className="flex items-center gap-1.5">
          <span className="text-[var(--text-tertiary)]">PID:</span>
          <span className="text-[var(--text-primary)] font-mono">{data.pid}</span>
        </div>
        {data.ppid && (
          <div className="flex items-center gap-1.5">
            <span className="text-[var(--text-tertiary)]">PPID:</span>
            <span className="text-[var(--text-secondary)] font-mono">{data.ppid}</span>
          </div>
        )}
        <span className={`badge ${data.success ? 'badge-success' : 'badge-error'}`}>
          {data.success ? 'success' : 'failed'}
        </span>
      </div>
    );
  }

  if (data) {
    return <ExpandableContent content={JSON.stringify(data, null, 2)} isJson />;
  }

  return null;
}

export function EventStream({ events, selectedSession }: EventStreamProps) {
  const filteredEvents = useMemo(() => {
    if (!selectedSession) return events;
    return events.filter((e) => e.session_id === selectedSession || e.session_id === '');
  }, [events, selectedSession]);

  if (filteredEvents.length === 0) {
    return (
      <div className="flex items-center justify-center h-full">
        <div className="text-center">
          <div className="w-16 h-16 rounded-2xl bg-[var(--surface)] border border-[var(--border)] flex items-center justify-center mx-auto">
            <IconCloud className="w-8 h-8 text-[var(--text-tertiary)]" />
          </div>
          <p className="mt-4 text-[var(--text-secondary)] font-medium">Waiting for events...</p>
          <p className="mt-2 text-sm text-[var(--text-tertiary)]">
            Run <code className="px-2 py-1 bg-[var(--bg-tertiary)] rounded font-mono text-xs">conductor run claude</code> to start
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="h-full overflow-y-auto p-4">
      <div className="space-y-2 max-w-4xl">
        {filteredEvents.map((event) => {
          const config = eventTypeConfig[event.type];
          const details = <EventDetails event={event} />;

          // Skip events with no meaningful details
          if (isIOData(event.data) && !event.data.content.trim()) {
            return null;
          }

          return (
            <div
              key={event.id}
              className="card card-hover p-4"
            >
              <div className="flex items-center gap-3">
                <span className="text-xs text-[var(--text-tertiary)] font-mono tabular-nums">
                  {formatTimestamp(event.timestamp)}
                </span>
                <span className={`badge ${config.bgColor} ${config.color}`}>
                  {config.label}
                </span>
                {event.session_id && (
                  <span className="text-xs font-mono text-[var(--text-tertiary)] ml-auto" title={event.session_id}>
                    {event.session_id.slice(0, 8)}
                  </span>
                )}
              </div>
              {details}
            </div>
          );
        })}
      </div>
    </div>
  );
}
