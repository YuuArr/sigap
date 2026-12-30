const PATHS = {
  home: 'M3 10.5 10 4l7 6.5V17a1 1 0 0 1-1 1h-4v-5H8v5H4a1 1 0 0 1-1-1z',
  pc: 'M3 4h14v9H3zM7 17h6M10 13v4',
  ticket: 'M3 6h14v3a2 2 0 0 0 0 4v3H3v-3a2 2 0 0 0 0-4zM12 6v10',
  plus: 'M10 4v12M4 10h12',
  key: 'M12.5 3a4.5 4.5 0 1 1-2.9 7.9L4 16.5V18H2v-3l5.6-5.6A4.5 4.5 0 0 1 12.5 3zM13.5 6.5h.01',
  user: 'M10 10a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM3.5 18a6.5 6.5 0 0 1 13 0',
  plug: 'M7 2v4M13 2v4M5 6h10v3a5 5 0 0 1-10 0zM10 14v4',
} as const

export type IconName = keyof typeof PATHS

export function Icon({ name, size = 18 }: { name: IconName; size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={PATHS[name]} />
    </svg>
  )
}
