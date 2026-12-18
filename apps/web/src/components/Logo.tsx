interface LogoProps {
  imgClassName?: string
  textClassName?: string
}

/** Marca JarLynx: tile Signal JL (favicon.svg) + wordmark Archivo. */
export function Logo({ imgClassName = 'h-9 w-9', textClassName = 'text-xl' }: LogoProps) {
  return (
    <span className="inline-flex items-center gap-2">
      <img src="/favicon.svg" alt="" className={imgClassName} />
      <span className={`font-display font-extrabold tracking-tight ${textClassName}`}>
        <span className="text-gray-900">jar</span>
        <span className="text-primary-600">lynx</span>
      </span>
    </span>
  )
}
