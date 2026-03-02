import { useTheme } from '../hooks/useTheme';
import { IconConductor, IconSun, IconMoon, IconMonitor, IconRefresh, IconTrash } from './ui/Icons';

interface HeaderProps {
  connected: boolean;
  eventCount: number;
  onClearEvents: () => void;
}

export function Header({ connected, eventCount, onClearEvents }: HeaderProps) {
  const { theme, setTheme } = useTheme();

  const cycleTheme = () => {
    const themes: Array<'light' | 'dark' | 'system'> = ['light', 'dark', 'system'];
    const currentIndex = themes.indexOf(theme);
    const nextIndex = (currentIndex + 1) % themes.length;
    setTheme(themes[nextIndex]);
  };

  const ThemeIcon = theme === 'light' ? IconSun : theme === 'dark' ? IconMoon : IconMonitor;

  return (
    <header className="h-14 border-b border-[var(--border)] bg-[var(--bg-secondary)] flex items-center justify-between px-4">
      <div className="flex items-center gap-4">
        {/* Logo */}
        <div className="flex items-center gap-2">
          <div className="w-8 h-8 rounded-md bg-accent/10 flex items-center justify-center">
            <IconConductor className="w-5 h-5 text-accent" />
          </div>
          <span className="font-semibold text-[var(--text-primary)]">Conductor</span>
        </div>

        {/* Connection Status */}
        <div className="flex items-center gap-2 px-3 py-1.5 rounded-md bg-[var(--surface)] border border-[var(--border)]">
          <span
            className={`status-dot ${connected ? 'status-dot-running' : 'status-dot-error'}`}
          />
          <span className="text-xs font-medium text-[var(--text-secondary)]">
            {connected ? 'Connected' : 'Disconnected'}
          </span>
        </div>
      </div>

      <div className="flex items-center gap-2">
        {/* Event Count */}
        <div className="flex items-center gap-2 px-3 py-1.5">
          <span className="text-xs text-[var(--text-tertiary)]">Events</span>
          <span className="text-xs font-mono font-medium text-[var(--text-primary)]">
            {eventCount.toLocaleString()}
          </span>
        </div>

        {/* Refresh Button */}
        <button
          className="btn btn-ghost btn-icon btn-sm"
          title="Refresh"
        >
          <IconRefresh className="w-4 h-4" />
        </button>

        {/* Clear Events */}
        <button
          onClick={onClearEvents}
          className="btn btn-ghost btn-icon btn-sm"
          title="Clear events"
        >
          <IconTrash className="w-4 h-4" />
        </button>

        {/* Divider */}
        <div className="w-px h-6 bg-[var(--border)] mx-1" />

        {/* Theme Toggle */}
        <button
          onClick={cycleTheme}
          className="btn btn-ghost btn-icon btn-sm"
          title={`Theme: ${theme}`}
        >
          <ThemeIcon className="w-4 h-4" />
        </button>
      </div>
    </header>
  );
}
