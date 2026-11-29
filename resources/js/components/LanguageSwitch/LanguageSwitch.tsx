import { usePage } from '@inertiajs/react'
import { getServerRoute } from '@core/lib/server_routes'
import { useI18n, useT } from '../../lib/i18n'

/** A language's name in that language, e.g. "français" for "fr". */
export function nativeName(locale: string): string {
  try {
    const name = new Intl.DisplayNames([locale], { type: 'language' }).of(locale)
    return name ? name.charAt(0).toLocaleUpperCase(locale) + name.slice(1) : locale
  } catch {
    return locale
  }
}

/** Chooses the language for this browser; hidden when only one is available. */
export function LanguageSwitch({ className = '' }: { className?: string }) {
  const i18n = useI18n()
  const t = useT()
  const { props, url } = usePage<{ csrf_token?: string }>()
  const update = getServerRoute('locale.update')
  if (i18n.locales.length < 2 || !update) return null
  return (
    <form className={`ui-language ${className}`.trim()} {...update.form({})}>
      <input type="hidden" name="_token" value={props.csrf_token ?? ''} />
      <input type="hidden" name="return" value={url} />
      <label className="ui-language-label">
        <span>{t('core.language')}</span>
        <select
          name="locale"
          defaultValue={i18n.locale}
          onChange={(event) => event.currentTarget.form?.requestSubmit()}
        >
          {i18n.locales.map((locale) => (
            <option key={locale} value={locale} lang={locale}>
              {nativeName(locale)}
            </option>
          ))}
        </select>
      </label>
      <noscript>
        <button type="submit">{t('core.language_apply')}</button>
      </noscript>
    </form>
  )
}
