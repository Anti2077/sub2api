// Dark-mode roles are shared by Tailwind and the contrast audit. Keep ordinary
// text >= 4.5:1 on raised/hover surfaces and control boundaries >= 3:1.
export const darkTheme = {
  surface: {
    page: '#050910',
    card: '#0c131e',
    raised: '#121e2c',
    hover: '#192739',
    selected: '#1c354b'
  },
  content: {
    primary: '#eef5f4',
    secondary: '#c0d2da',
    muted: '#a5bac6',
    link: '#9bd4ea'
  },
  control: {
    border: '#829ead',
    divider: '#243345',
    focus: '#a6def1',
    action: '#3468a1',
    'action-hover': '#2d5b8b'
  },
  status: {
    success: '#6ee7b7',
    'success-bg': '#12352e',
    warning: '#fcd34d',
    'warning-bg': '#3a3018',
    danger: '#fda4af',
    'danger-bg': '#3c2230',
    info: '#93c5fd',
    'info-bg': '#203c60'
  }
}

// Compatibility aliases for existing dark:* utilities across custom and
// upstream pages. New shared components use the roles above. These aliases
// keep legacy surfaces neutral without overriding explicit component colors.
export const darkPalette = {
  50: '#f3f7fc',
  100: darkTheme.content.primary,
  200: '#ccd8e6',
  300: darkTheme.content.secondary,
  400: darkTheme.content.muted,
  500: darkTheme.content.muted,
  600: '#62748c',
  700: darkTheme.control.divider,
  800: darkTheme.surface.raised,
  900: darkTheme.surface.card,
  950: darkTheme.surface.page
}
