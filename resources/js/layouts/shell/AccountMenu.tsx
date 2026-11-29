import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { getServerRoute } from '@core/lib/server_routes'
import { useEffect, useState } from 'react'
import { useApp } from '../../lib/app'
import { Link } from '@inertiajs/react'
import { Avatar } from '../../components/Avatar'
import { Glyph } from '../../components/Glyph'
import { LanguageSwitch } from '../../components/LanguageSwitch'
import { toast } from '../../components/Toaster'
import type { ShellView } from '../../types/generated'

export interface AccountMenuProps {
  shell: ShellView
  csrf: string
}

const themes = [
  { value: 'light', label: 'core.light', glyph: 'light-mode' },
  { value: 'system', label: 'core.system', glyph: 'desktop' },
  { value: 'dark', label: 'core.dark', glyph: 'dark-mode' },
]

/**
 * The account menu, the only place the account lives in the shell: the
 * person, theme, language, account, workspace settings and sign out. Help
 * opens from the sidebar footer.
 * The trigger is the avatar; the name stays in its text (visually hidden)
 * so the trigger is named by it.
 */
export function AccountMenu({ shell, csrf }: AccountMenuProps) {
  const product = useApp()
  const [theme, setTheme] = useState(shell.settings.theme || 'light')
  const account = getServerRoute('auth.account')
  const logout = getServerRoute('auth.logout')

  useEffect(() => {
    if (shell.settings.theme) {
      setTheme(shell.settings.theme)
      document.documentElement.dataset.uiTheme = shell.settings.theme
    }
  }, [shell.settings.theme])

  const changeTheme = (next: string) => {
    setTheme(next)
    document.documentElement.dataset.uiTheme = next
    document.querySelector('meta[name="color-scheme"]')?.setAttribute('content', next === 'system' ? 'light dark' : next)
    const body = new URLSearchParams({ _token: csrf, theme: next, return: shell.returnPath })
    fetch(routes.workspace.theme.store.url(), {
      method: 'POST',
      body,
      credentials: 'same-origin',
      headers: { Accept: 'application/json', 'X-CSRF-TOKEN': csrf },
    })
      .then((res) => {
        if (!res.ok) throw new Error(String(res.status))
      })
      .catch(() => {
        toast(t('core.your_theme_could_not_be_saved'), 'warning')
      })
  }

  const name = shell.actor?.name || t('core.user')
  return (
    <details className="ui-ws-user ui-menu" data-ws-menu="">
      {/* Name first, then a hidden "account menu" (no aria-label). */}
      <summary>
        <Avatar name={shell.actor?.name || ''} src={shell.actor?.avatarUrl} size="sm" />
        <span className="ui-sr-only">
          {name}, {t('core.account_menu')}
        </span>
      </summary>
      <div className="ui-menu-panel ui-menu-panel-end">
        <div className="ui-ws-user-card">
          <Avatar name={shell.actor?.name || ''} src={shell.actor?.avatarUrl} size="lg" />
          <div>
            <p className="ui-ws-user-card-name">{shell.actor?.name}</p>
            <p className="ui-ws-user-card-email">{shell.actor?.email}</p>
            {shell.actor?.roles && <p className="ui-ws-user-card-roles">{shell.actor.roles.join(', ')}</p>}
            {shell.realm === 'tenant' && <p className="ui-ws-user-card-product">{product.name}</p>}
          </div>
        </div>

        <div className="ui-theme-switch" role="group" aria-label={t('core.theme')}>
          {themes.map((item) => (
            <button
              key={item.value}
              type="button"
              aria-pressed={theme === item.value}
              data-tip={t('core.label_theme', { label: t(item.label) })}
              onClick={() => changeTheme(item.value)}
            >
              <Glyph name={item.glyph} />
              <span>{t(item.label)}</span>
            </button>
          ))}
        </div>

        <LanguageSwitch className="ui-ws-menu-language" />
        {account && <Link className="ui-menu-item" href={account.url({})} aria-current={shell.active === 'account' ? 'page' : undefined}>
          <Glyph name="profile" />
          <span>{t('core.my_account')}</span>
        </Link>}
        <Link className="ui-menu-item" href={routes.workspace.settings.show.url() + "?section=lists"}>
          <Glyph name="density" />
          <span>{t('core.display_settings')}</span>
        </Link>
        <Link className="ui-menu-item" href={routes.workspace.settings.show.url()}>
          <Glyph name="settings" />
          <span>{t('core.workspace_settings')}</span>
        </Link>

        {logout && <form {...logout.form({})}>
          <input type="hidden" name="_token" value={csrf} />
          <button className="ui-menu-item" type="submit" data-busy-label={t('core.signing_out')}>
            <Glyph name="sign-out" />
            <span data-submit-label="">{t('core.sign_out')}</span>
          </button>
        </form>}
      </div>
    </details>
  )
}
