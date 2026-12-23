import type { ReactNode } from 'react';
import { Moon, Sun } from 'lucide-react';
import { useI18n } from '../i18n/context';
import { useTheme } from '../lib/theme';
import { Button, GlassPanel, Input } from './ui';

/** Frame of the pages outside the app: sign-in, invite and password reset. */
export function AuthShell({ title, subtitle, children }: { title: string; subtitle?: string; children: ReactNode }) {
  const { locale, setLocale } = useI18n();
  const { theme, toggleTheme } = useTheme();
  return (
    <div className="min-h-screen bg-background text-foreground flex flex-col items-center justify-center p-4">
      <div className="fixed top-4 right-4 flex items-center gap-2">
        <Button
          variant="outline"
          size="sm"
          onClick={() => setLocale(locale === 'de' ? 'en' : 'de')}
          className="h-9 min-w-[44px] font-data text-xs font-semibold uppercase"
        >
          {locale.toUpperCase()}
        </Button>
        <Button variant="outline" size="sm" onClick={toggleTheme} className="h-9 w-9 min-w-[44px] px-0">
          {theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
        </Button>
      </div>
      <div className="w-full max-w-md space-y-6">
        <div className="flex flex-col items-center text-center space-y-3">
          <img src={theme === 'dark' ? '/icons/wordmark-dark.svg' : '/icons/wordmark-light.svg'} alt="Omerta" className="h-12 w-auto" />
        </div>
        <GlassPanel variant="featured" className="space-y-5">
          <div>
            <h1 className="text-xl font-bold tracking-tight">{title}</h1>
            {subtitle && <p className="mt-1 text-sm text-muted-foreground">{subtitle}</p>}
          </div>
          {children}
        </GlassPanel>
      </div>
    </div>
  );
}

export function FormError({ children }: { children?: ReactNode }) {
  if (!children) return null;
  return (
    <div role="alert" className="rounded-md border border-status-critical/40 bg-status-critical/10 px-3 py-2 text-sm status-critical">
      {children}
    </div>
  );
}

export function Field({
  id,
  label,
  hint,
  ...props
}: { id: string; label: string; hint?: string } & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
        {label}
      </label>
      <Input id={id} {...props} />
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}
