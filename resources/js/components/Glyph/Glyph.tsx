export interface GlyphProps {
  name: string
  className?: string
}

export function Glyph({ name, className }: GlyphProps) {
  const classes = className ? `ui-glyph ${className}` : 'ui-glyph'
  return <span className={classes} data-glyph={name} aria-hidden="true" />
}
