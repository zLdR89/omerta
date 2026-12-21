import { cn } from './ui';

/**
 * Counter-rotating Omerta vault-dial spinner (outer ring clockwise, brass inner arc
 * counter-clockwise around 256,256). Respects prefers-reduced-motion.
 */
export function BrandSpinner({ size = 44, className }: { size?: number; className?: string }) {
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 512 512"
      width={size}
      height={size}
      aria-hidden="true"
      className={cn('shrink-0', className)}
    >
      <g
        className="origin-center motion-safe:animate-[spin_2.4s_linear_infinite]"
        style={{ transformOrigin: '256px 256px' }}
      >
        <path
          d="M 408.4 168.0 A 176 176 0 1 1 344.0 103.6 L 318.0 148.6 A 124 124 0 1 0 363.4 194.0 Z"
          className="fill-foreground"
        />
      </g>
      <g
        className="origin-center motion-safe:animate-[spin_1.2s_linear_infinite_reverse]"
        style={{ transformOrigin: '256px 256px' }}
      >
        <path
          d="M 173.3 286.1 A 88 88 0 1 1 225.9 338.7 L 241.6 295.5 A 42 42 0 1 0 216.5 270.4 Z"
          className="fill-primary"
        />
      </g>
    </svg>
  );
}
