import { useState } from 'react';
import { useWebSocket } from './hooks/useWebSocket';
import { ThemeProvider } from './components/ThemeProvider';
import { Header } from './components/Header';
import { SessionList } from './components/SessionList';
import { EventStream } from './components/EventStream';

function AppContent() {
  const [selectedSession, setSelectedSession] = useState<string | null>(null);

  // Determine WebSocket URL based on current location
  const wsUrl = `ws://${window.location.host}/ws`;

  const { events, connected, clearEvents } = useWebSocket({
    url: wsUrl,
    maxEvents: 500,
  });

  return (
    <div className="h-screen flex flex-col bg-[var(--bg-primary)] text-[var(--text-primary)]">
      <Header
        connected={connected}
        eventCount={events.length}
        onClearEvents={clearEvents}
      />

      <div className="flex-1 flex overflow-hidden">
        {/* Sidebar */}
        <aside className="w-64 bg-[var(--bg-secondary)] border-r border-[var(--border)] flex flex-col">
          <div className="px-4 py-3 border-b border-[var(--border)]">
            <h2 className="text-xs font-semibold text-[var(--text-tertiary)] uppercase tracking-wider">
              Sessions
            </h2>
          </div>
          <div className="flex-1 overflow-hidden">
            <SessionList
              events={events}
              selectedSession={selectedSession}
              onSelectSession={setSelectedSession}
            />
          </div>
        </aside>

        {/* Main content */}
        <main className="flex-1 overflow-hidden bg-[var(--bg-primary)]">
          <EventStream events={events} selectedSession={selectedSession} />
        </main>
      </div>
    </div>
  );
}

function App() {
  return (
    <ThemeProvider>
      <AppContent />
    </ThemeProvider>
  );
}

export default App;
