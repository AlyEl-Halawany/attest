// The surface a technician reads at arm's length, often in a plant room with
// the lights off or outdoors in the sun. Dark, high contrast, one accent for
// the thing that needs a decision, monospaced numbers so digits do not shift
// as they change.
export const color = {
  base: '#0B0C0E',
  surface: '#111316',
  raised: '#16181C',
  hairline: '#24272C',
  hairlineStrong: '#33373D',
  ink: '#F2F3F5',
  inkMuted: '#9AA0A6',
  inkFaint: '#6B7076',
  accent: '#C8F751',
  accentInk: '#0B0C0E',
  warning: '#F5A623',
  danger: '#FF5C5C',
  ok: '#5CE0A0',
} as const;

export const space = { xs: 4, sm: 8, md: 12, lg: 16, xl: 24, xxl: 32 } as const;

export const font = {
  micro: 10,
  label: 11,
  body: 15,
  title: 20,
  display: 28,
  mono: 13,
} as const;

export const radius = { none: 0, sm: 2 } as const;
