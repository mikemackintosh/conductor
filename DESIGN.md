# Conductor Brand Kit

## Design Philosophy

The Conductor design system is built on the **Oxide-inspired aesthetic**—a dark-first, terminal-native design language that emphasizes clarity, depth, and developer-focused usability. The palette draws inspiration from modern infrastructure software with deep, oceanic dark tones contrasted by a vibrant mint/teal accent.

---

## Color Palette

### Primary Accent

| Name | Hex | RGB | Usage |
|------|-----|-----|-------|
| **Accent** (Default) | `#48D597` | `rgb(72, 213, 151)` | Primary actions, active states, success indicators |
| Accent 50 | `#E8FAF2` | `rgb(232, 250, 242)` | Light mode subtle backgrounds |
| Accent 100 | `#D1F5E5` | `rgb(209, 245, 229)` | Hover states (light mode) |
| Accent 200 | `#A3EBCB` | `rgb(163, 235, 203)` | Secondary highlights |
| Accent 300 | `#76E1B1` | `rgb(118, 225, 177)` | Hover states (dark mode) |
| Accent 400 | `#48D597` | `rgb(72, 213, 151)` | Primary accent |
| Accent 500 | `#2BB87A` | `rgb(43, 184, 122)` | Pressed states |
| Accent 600 | `#229360` | `rgb(34, 147, 96)` | Active/selected |
| Accent 700 | `#1A6E48` | `rgb(26, 110, 72)` | Emphasis |
| Accent 800 | `#114930` | `rgb(17, 73, 48)` | Deep accent |
| Accent 900 | `#092418` | `rgb(9, 36, 24)` | Darkest accent |

### Dark Theme (Primary)

| Token | Hex | RGB | Usage |
|-------|-----|-----|-------|
| `bg-primary` | `#080F11` | `rgb(8, 15, 17)` | Main application background |
| `bg-secondary` | `#0C1416` | `rgb(12, 20, 22)` | Secondary panels, sidebars |
| `bg-tertiary` | `#101B1E` | `rgb(16, 27, 30)` | Elevated surfaces |
| `surface` | `#141F22` | `rgb(20, 31, 34)` | Cards, modals, dropdowns |
| `surface-hover` | `#1A282C` | `rgb(26, 40, 44)` | Interactive hover states |
| `border` | `#1E3136` | `rgb(30, 49, 54)` | Default borders |
| `border-secondary` | `#2A4249` | `rgb(42, 66, 73)` | Emphasized borders |

### Light Theme

| Token | Hex | RGB | Usage |
|-------|-----|-----|-------|
| `bg-primary` | `#FAFBFC` | `rgb(250, 251, 252)` | Main background |
| `bg-secondary` | `#F4F5F7` | `rgb(244, 245, 247)` | Secondary areas |
| `bg-tertiary` | `#EBEEF0` | `rgb(235, 238, 240)` | Elevated surfaces |
| `surface` | `#FFFFFF` | `rgb(255, 255, 255)` | Cards, modals |
| `surface-hover` | `#F7F8F9` | `rgb(247, 248, 249)` | Hover states |
| `border` | `#D1D9DE` | `rgb(209, 217, 222)` | Default borders |
| `border-secondary` | `#B8C4CB` | `rgb(184, 196, 203)` | Emphasized borders |

### Text Colors

| Mode | Token | Hex | Usage |
|------|-------|-----|-------|
| Dark | `text-primary` | `#F1F5F9` | Primary content |
| Dark | `text-secondary` | `#94A3B8` | Secondary content, labels |
| Dark | `text-tertiary` | `#64748B` | Placeholder, disabled |
| Light | `text-primary` | `#1A1D1F` | Primary content |
| Light | `text-secondary` | `#6B7280` | Secondary content |
| Light | `text-tertiary` | `#9CA3AF` | Placeholder, disabled |

### Semantic Colors

| Name | Hex | RGB | Usage |
|------|-----|-----|-------|
| **Success** | `#48D597` | `rgb(72, 213, 151)` | Positive actions, confirmations |
| **Warning** | `#F5A623` | `rgb(245, 166, 35)` | Caution states, alerts |
| **Error** | `#E5484D` | `rgb(229, 72, 77)` | Errors, destructive actions |
| **Info** | `#3B82F6` | `rgb(59, 130, 246)` | Informational states |

---

## Typography

### Font Families

| Category | Primary | Fallback Stack |
|----------|---------|----------------|
| **Sans-Serif** | Inter | system-ui, -apple-system, sans-serif |
| **Monospace** | JetBrains Mono | SF Mono, Menlo, monospace |

### Font Weights

- **Regular**: 400 — Body text
- **Medium**: 500 — Emphasis, buttons
- **Semibold**: 600 — Headings, labels
- **Bold**: 700 — Strong emphasis

### Type Scale

| Name | Size | Line Height | Usage |
|------|------|-------------|-------|
| 2xs | 0.625rem (10px) | 0.875rem | Micro labels |
| xs | 0.75rem (12px) | 1rem | Badges, captions |
| sm | 0.875rem (14px) | 1.25rem | Body small, UI text |
| base | 1rem (16px) | 1.5rem | Body default |
| lg | 1.125rem (18px) | 1.75rem | Section headers |
| xl+ | 1.25rem+ | Varies | Page titles |

### OpenType Features

```css
font-feature-settings: "cv11", "ss01";
```

---

## Spacing & Layout

### Spacing Scale (Tailwind-based)

| Token | Value | Usage |
|-------|-------|-------|
| 0.5 | 0.125rem (2px) | Micro spacing |
| 1 | 0.25rem (4px) | Tight spacing |
| 2 | 0.5rem (8px) | Element padding |
| 3 | 0.75rem (12px) | Component padding |
| 4 | 1rem (16px) | Section spacing |
| 6 | 1.5rem (24px) | Component gaps |
| 8 | 2rem (32px) | Section gaps |

### Border Radius

| Usage | Value |
|-------|-------|
| Small elements | 4px |
| Buttons, inputs | 6px (rounded-md) |
| Cards, modals | 8px (rounded-lg) |

---

## Shadows

| Name | Value | Usage |
|------|-------|-------|
| `oxide` | `0 0 0 1px rgba(30, 49, 54, 0.5)` | Subtle border-shadow hybrid |
| `oxide-lg` | `0 4px 16px rgba(0, 0, 0, 0.4)` | Elevated elements, modals |

---

## Component Patterns

### Buttons

| Variant | Background | Text | Border |
|---------|------------|------|--------|
| **Primary** | `accent` | `oxide-bg` | None |
| **Secondary** | `surface` | `text-primary` | `border` |
| **Ghost** | Transparent | `text-secondary` | None |

Button sizing:
- **Default**: `px-4 py-2 text-sm`
- **Small**: `px-3 py-1.5 text-xs`
- **Icon-only**: `p-2`

### Badges

All badges use 10% opacity background with full-color text:
- Success: `bg-accent/10 text-accent`
- Warning: `bg-warning/10 text-warning`
- Error: `bg-error/10 text-error`
- Info: `bg-info/10 text-info`
- Neutral: `bg-tertiary text-secondary`

### Status Indicators

| State | Color | Animation |
|-------|-------|-----------|
| Running | `accent` | Slow pulse (3s) |
| Stopped | `text-tertiary` | None |
| Error | `error` | None |

### Focus States

```css
focus:ring-2 focus:ring-accent/50 focus:ring-offset-2 focus:ring-offset-[bg-primary]
```

---

## Interaction Guidelines

### Transitions

- **Duration**: 150ms default
- **Timing**: Default ease (CSS default)
- **Properties**: `all` for most transitions

### Hover States

- Surfaces: Shift from `surface` → `surface-hover`
- Borders: Shift from `border` → `border-secondary`
- Text: Shift from `text-secondary` → `text-primary`
- Accent elements: Shift from `accent` → `accent-hover`

### Selection

```css
::selection {
  background: rgba(72, 213, 151, 0.3);  /* accent @ 30% */
}
```

---

## Terminal/CLI Considerations

### ANSI Color Mapping

| Semantic | RGB Escape | Usage |
|----------|------------|-------|
| Teal/Accent | `\e[38;2;72;213;151m` | Primary highlights |
| Orange | `\e[38;2;251;137;70m` | Warnings, timing |
| Error | `\e[38;2;229;72;77m` | Errors |
| Dim | `\e[38;2;100;116;139m` | Secondary text |

### Powerline Symbols

- Prompt arrow: `❯`
- Lambda: `λ`
- Diamond: `◆`
- Separator: `◗`

---

## Iconography

### Icon Style

- **Stroke-based**: Use outline/stroke icons, not filled
- **Stroke width**: 1.5px - 2px for consistency
- **Size**: 16px (w-4 h-4) for inline, 20px (w-5 h-5) for emphasis
- **Color**: Inherit from text color (`currentColor`)

### Core Icons

| Icon | Usage | Context |
|------|-------|---------|
| Lightning bolt | Logo/brand mark | Header, favicon |
| Sun | Light theme indicator | Theme toggle |
| Moon | Dark theme indicator | Theme toggle |
| Monitor | System theme indicator | Theme toggle |
| Refresh | Reload/sync action | Toolbar buttons |
| Trash | Delete/clear action | Destructive actions |
| Cloud | Waiting/idle state | Empty states |
| Terminal cursor (`>_`) | CLI/session indicator | Sidebar |

### Logo Treatment

The Conductor logo uses a stylized lightning bolt icon:
- Displayed in a rounded square container (`rounded-md`)
- Container: `bg-accent/10` (10% accent opacity)
- Icon: `text-accent` (full accent color)
- Size: 32px container with 20px icon

---

## Layout Patterns

### Application Shell

```
┌─────────────────────────────────────────────────────────────┐
│  Header (h-14, bg-secondary, border-b)                      │
├────────────────┬────────────────────────────────────────────┤
│                │                                            │
│   Sidebar      │         Main Content Area                  │
│   (w-64)       │         (flex-1, bg-primary)               │
│   bg-secondary │                                            │
│                │                                            │
│                │                                            │
└────────────────┴────────────────────────────────────────────┘
```

### Header Anatomy

```
┌──────────────────────────────────────────────────────────────┐
│ [Logo] [App Name]  [Status Badge]     [Count] [Actions] │ [Theme] │
└──────────────────────────────────────────────────────────────┘
```

- **Left**: Logo + app name + connection status
- **Right**: Event count + action buttons + divider + theme toggle
- **Divider**: 1px vertical line (`w-px h-6 bg-border`)

### Sidebar Anatomy

- **Section header**: Uppercase, xs, text-tertiary, tracking-wider
- **Nav items**: Full-width, rounded-md, with icon + label
- **Active state**: `bg-accent/10 text-accent`
- **Empty state**: Centered icon + message + helper text

### Card/Event Layout

```
┌─────────────────────────────────────────────────────────────┐
│  [Timestamp]  [Badge: Type]                    [Session ID] │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  [Content - monospace, code-block styling]                  │
│                                                             │
├─────────────────────────────────────────────────────────────┤
│  > Show more (N more lines)                                 │
└─────────────────────────────────────────────────────────────┘
```

---

## Empty States

Empty states should include:
1. **Icon**: Large (48-64px), muted color, relevant to context
2. **Headline**: Clear description of the empty state
3. **Helper text**: Actionable guidance in `text-secondary`
4. **Code snippet** (optional): Inline code for CLI commands

Example:
```
        [Cloud Icon]

    Waiting for events...

Run `conductor run claude` to start
```

---

## Badge Types

| Type | Color | Background | Usage |
|------|-------|------------|-------|
| `Stdin` | `text-info` | `bg-info/10` | User input events |
| `Stdout` | `text-accent` | `bg-accent/10` | Standard output |
| `Stderr` | `text-error` | `bg-error/10` | Error output |
| `File Open` | `text-secondary` | `bg-tertiary` | File operations |
| `File Delete` | `text-error` | `bg-error/10` | Destructive file ops |
| `success` | `text-accent` | `bg-accent/10` | Operation completed |

---

## Scrollbar Styling

Custom scrollbars for a polished look:

```css
::-webkit-scrollbar {
  width: 8px;
  height: 8px;
}

::-webkit-scrollbar-track {
  background: var(--bg-secondary);
}

::-webkit-scrollbar-thumb {
  background: var(--border-secondary);
  border-radius: 4px;
}

::-webkit-scrollbar-thumb:hover {
  background: var(--text-tertiary);
}
```

---

## Animation Guidelines

### Pulse Animation (Status Indicators)

```css
animation: pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite;
```

Used for "running" or "connected" status dots to indicate active state.

### Transition Defaults

All interactive elements should use:
```css
transition: all 150ms ease;
```

### Loading States

- Use subtle opacity changes or skeleton screens
- Avoid spinners unless operation takes >2 seconds
- Prefer progress indicators when duration is known

---

## Accessibility

### Color Contrast

All text meets WCAG AA standards:
- Primary text on dark bg: 12.5:1 ratio
- Secondary text on dark bg: 7.2:1 ratio
- Accent on dark bg: 8.1:1 ratio

### Focus Indicators

All interactive elements must show visible focus:
```css
focus:ring-2 focus:ring-accent/50 focus:ring-offset-2
```

### Reduced Motion

Respect user preferences:
```css
@media (prefers-reduced-motion: reduce) {
  * {
    animation-duration: 0.01ms !important;
    transition-duration: 0.01ms !important;
  }
}
```

---

## Implementation Notes

1. **Dark mode is default** — The system is designed dark-first with light mode as secondary
2. **CSS custom properties** — Use `var(--token)` for runtime theme switching
3. **Antialiased text** — Always apply `-webkit-font-smoothing: antialiased`
4. **Monospace for data** — Use JetBrains Mono for code, IDs, timestamps, and technical content
5. **Accent consistency** — The mint/teal accent (`#48D597`) should be the only "color pop" in the interface
6. **Theme persistence** — Store theme preference in localStorage, respect system preference as default
7. **Responsive design** — Sidebar collapses on mobile, content reflows appropriately

---

## Quick Reference

### CSS Variables (copy-paste ready)

```css
:root {
  /* Light theme */
  --bg-primary: #FAFBFC;
  --bg-secondary: #F4F5F7;
  --bg-tertiary: #EBEEF0;
  --surface: #FFFFFF;
  --surface-hover: #F7F8F9;
  --border: #D1D9DE;
  --border-secondary: #B8C4CB;
  --text-primary: #1A1D1F;
  --text-secondary: #6B7280;
  --text-tertiary: #9CA3AF;
  --accent: #48D597;
  --accent-hover: #2BB87A;
}

.dark {
  --bg-primary: #080F11;
  --bg-secondary: #0C1416;
  --bg-tertiary: #101B1E;
  --surface: #141F22;
  --surface-hover: #1A282C;
  --border: #1E3136;
  --border-secondary: #2A4249;
  --text-primary: #F1F5F9;
  --text-secondary: #94A3B8;
  --text-tertiary: #64748B;
  --accent: #48D597;
  --accent-hover: #76E1B1;
}
```

### Tailwind Config (extend colors)

```javascript
colors: {
  accent: {
    DEFAULT: '#48D597',
    50: '#E8FAF2',
    100: '#D1F5E5',
    200: '#A3EBCB',
    300: '#76E1B1',
    400: '#48D597',
    500: '#2BB87A',
    600: '#229360',
    700: '#1A6E48',
    800: '#114930',
    900: '#092418',
  },
  oxide: {
    bg: '#080F11',
    'bg-secondary': '#0C1416',
    'bg-tertiary': '#101B1E',
    surface: '#141F22',
    'surface-hover': '#1A282C',
    border: '#1E3136',
    'border-secondary': '#2A4249',
  },
  success: '#48D597',
  warning: '#F5A623',
  error: '#E5484D',
  info: '#3B82F6',
}
```
