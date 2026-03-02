import { useMemo } from 'react';
import type { Event } from '../types/events';
import { isSessionStartData } from '../types/events';
import { IconTerminal, IconActivity } from './ui/Icons';

interface SessionInfo {
  id: string;
  tool: string;
  startTime: Date;
  isActive: boolean;
}

interface SessionListProps {
  events: Event[];
  selectedSession: string | null;
  onSelectSession: (sessionId: string | null) => void;
}

export function SessionList({ events, selectedSession, onSelectSession }: SessionListProps) {
  const sessions = useMemo(() => {
    const sessionMap = new Map<string, SessionInfo>();
    const endedSessions = new Set<string>();

    // Process events in reverse order (oldest first)
    const reversedEvents = [...events].reverse();

    for (const event of reversedEvents) {
      if (event.type === 'session_start' && isSessionStartData(event.data)) {
        sessionMap.set(event.session_id, {
          id: event.session_id,
          tool: event.data.tool,
          startTime: new Date(event.timestamp),
          isActive: true,
        });
      } else if (event.type === 'session_end') {
        endedSessions.add(event.session_id);
      }
    }

    // Mark ended sessions
    for (const sessionId of endedSessions) {
      const session = sessionMap.get(sessionId);
      if (session) {
        session.isActive = false;
      }
    }

    // Return as array sorted by start time (newest first)
    return Array.from(sessionMap.values()).sort(
      (a, b) => b.startTime.getTime() - a.startTime.getTime()
    );
  }, [events]);

  const activeSessions = sessions.filter(s => s.isActive);
  const inactiveSessions = sessions.filter(s => !s.isActive);

  return (
    <div className="flex flex-col h-full">
      {/* Navigation Section */}
      <nav className="p-3 space-y-1">
        <button
          onClick={() => onSelectSession(null)}
          className={`nav-item w-full ${selectedSession === null ? 'nav-item-active' : ''}`}
        >
          <IconActivity className="w-4 h-4" />
          <span>All Events</span>
        </button>
      </nav>

      {/* Sessions Section */}
      <div className="flex-1 overflow-y-auto">
        {/* Active Sessions */}
        {activeSessions.length > 0 && (
          <div className="px-3 py-2">
            <h3 className="text-xs font-medium text-[var(--text-tertiary)] uppercase tracking-wider mb-2">
              Active Sessions
            </h3>
            <div className="space-y-1">
              {activeSessions.map((session) => (
                <SessionItem
                  key={session.id}
                  session={session}
                  isSelected={selectedSession === session.id}
                  onClick={() => onSelectSession(session.id)}
                />
              ))}
            </div>
          </div>
        )}

        {/* Inactive Sessions */}
        {inactiveSessions.length > 0 && (
          <div className="px-3 py-2">
            <h3 className="text-xs font-medium text-[var(--text-tertiary)] uppercase tracking-wider mb-2">
              Completed
            </h3>
            <div className="space-y-1">
              {inactiveSessions.map((session) => (
                <SessionItem
                  key={session.id}
                  session={session}
                  isSelected={selectedSession === session.id}
                  onClick={() => onSelectSession(session.id)}
                />
              ))}
            </div>
          </div>
        )}

        {/* Empty State */}
        {sessions.length === 0 && (
          <div className="px-4 py-8 text-center">
            <IconTerminal className="w-8 h-8 mx-auto text-[var(--text-tertiary)] opacity-50" />
            <p className="mt-3 text-sm text-[var(--text-tertiary)]">No sessions yet</p>
            <p className="mt-1 text-xs text-[var(--text-tertiary)] opacity-75">
              Run <code className="px-1.5 py-0.5 bg-[var(--bg-tertiary)] rounded font-mono">conductor run claude</code>
            </p>
          </div>
        )}
      </div>
    </div>
  );
}

interface SessionItemProps {
  session: SessionInfo;
  isSelected: boolean;
  onClick: () => void;
}

function SessionItem({ session, isSelected, onClick }: SessionItemProps) {
  return (
    <button
      onClick={onClick}
      className={`w-full text-left p-2.5 rounded-md transition-all duration-150 group ${
        isSelected
          ? 'bg-accent/10 border border-accent/30'
          : 'hover:bg-[var(--surface)] border border-transparent hover:border-[var(--border)]'
      }`}
    >
      <div className="flex items-center gap-2.5">
        <div className={`w-8 h-8 rounded-md flex items-center justify-center ${
          isSelected ? 'bg-accent/20' : 'bg-[var(--bg-tertiary)]'
        }`}>
          <IconTerminal className={`w-4 h-4 ${isSelected ? 'text-accent' : 'text-[var(--text-secondary)]'}`} />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2">
            <span className={`font-medium text-sm ${isSelected ? 'text-accent' : 'text-[var(--text-primary)]'}`}>
              {session.tool}
            </span>
            <span
              className={`status-dot ${
                session.isActive ? 'status-dot-running' : 'status-dot-stopped'
              }`}
            />
          </div>
          <div className="flex items-center gap-2 mt-0.5">
            <span className="text-xs font-mono text-[var(--text-tertiary)]">
              {session.id.slice(0, 8)}
            </span>
            <span className="text-xs text-[var(--text-tertiary)]">
              {session.startTime.toLocaleTimeString()}
            </span>
          </div>
        </div>
      </div>
    </button>
  );
}
