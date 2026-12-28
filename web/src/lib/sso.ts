/** Result the server appended after a sign-in at the identity provider; removed from the address. */
export function takeSSOResult(): { error?: string; connected?: boolean } {
  const url = new URL(window.location.href);
  const error = url.searchParams.get('sso_error') ?? undefined;
  const connected = url.searchParams.get('sso_connected') === '1' || undefined;
  if (error || connected) {
    url.searchParams.delete('sso_error');
    url.searchParams.delete('sso_connected');
    window.history.replaceState(window.history.state, '', url);
  }
  return { error, connected };
}

/** Own words for a known reason, so nothing from the address is shown as is. */
export const ssoErrorText = (errors: Record<string, string>, reason?: string) =>
  reason ? (errors[reason] ?? errors.failed) : '';
