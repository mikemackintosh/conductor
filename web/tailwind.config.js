/** @type {import('tailwindcss').Config} */
export default {
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
  ],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        // Oxide-inspired palette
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
        // Dark theme backgrounds (Oxide-style)
        oxide: {
          bg: '#080F11',
          'bg-secondary': '#0C1416',
          'bg-tertiary': '#101B1E',
          surface: '#141F22',
          'surface-hover': '#1A282C',
          border: '#1E3136',
          'border-secondary': '#2A4249',
        },
        // Light theme backgrounds
        light: {
          bg: '#FAFBFC',
          'bg-secondary': '#F4F5F7',
          'bg-tertiary': '#EBEEF0',
          surface: '#FFFFFF',
          'surface-hover': '#F7F8F9',
          border: '#D1D9DE',
          'border-secondary': '#B8C4CB',
        },
        // Semantic colors
        success: '#48D597',
        warning: '#F5A623',
        error: '#E5484D',
        info: '#3B82F6',
      },
      fontFamily: {
        sans: ['Inter', 'system-ui', '-apple-system', 'sans-serif'],
        mono: ['JetBrains Mono', 'SF Mono', 'Menlo', 'monospace'],
      },
      fontSize: {
        '2xs': ['0.625rem', { lineHeight: '0.875rem' }],
      },
      boxShadow: {
        'oxide': '0 0 0 1px rgba(30, 49, 54, 0.5)',
        'oxide-lg': '0 4px 16px rgba(0, 0, 0, 0.4)',
      },
      animation: {
        'pulse-slow': 'pulse 3s cubic-bezier(0.4, 0, 0.6, 1) infinite',
      },
    },
  },
  plugins: [],
}
