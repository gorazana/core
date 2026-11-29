import { t } from '@core/lib/i18n'
import { Glyph } from '../../components/Glyph'
import { HelpTip } from '../../components/HelpTip'
import { useApp } from '../../lib/app'
import type { ShellView } from '../../types/generated'

export interface TenantSwitcherProps {
  shell: ShellView
}

/**
 * Opens only server-authorized tenant hosts. Each host authenticates its own
 * account; this menu never selects an identity or changes the current scope.
 */
export function TenantSwitcher({ shell }: TenantSwitcherProps) {
  const product = useApp()
  if (shell.realm !== 'tenant') return null
  // The configured words are used as written (no case change) in
  // article-free phrases, so any noun and grammatical gender reads correctly.
  const tenant = product.tenantLabel
  if (shell.canSwitch && shell.tenants && shell.tenants.length > 1) {
    const heading = t('core.your_tenants_label', { tenants: product.tenantLabelPlural })
    const current = shell.tenant ? shell.tenant.name : t('core.choose_a_tenant_label', { tenant })
    return (
      <details className="ui-ws-tenant ui-menu" data-ws-menu="">
        <summary>
          <Glyph name="tenant" />
          {/* One text node names the control: separate elements would make
              accessible-name algorithms insert a space before the comma.
              It starts with the visible text (WCAG 2.5.3). */}
          <span aria-hidden="true">{current}</span>
          <span className="ui-sr-only">{`${current}, ${t('core.switch_tenant_label', { tenant })}`}</span>
          <Glyph name="chevron-down" />
        </summary>
        <div className="ui-menu-panel" role="group" aria-label={heading}>
          <p className="ui-menu-heading">{heading}</p>
          <HelpTip title={t('core.switch_tenant_label', { tenant })} body={t('core.tenant_switch_sign_in')} />
          {shell.tenants.map((item) => (
            <a key={item.id} className="ui-menu-item" href={item.href} aria-current={item.current ? 'true' : undefined}>
              <span>{item.name}</span>
              {item.current && <Glyph name="check" className="ui-menu-check" />}
            </a>
          ))}
        </div>
      </details>
    )
  }
  return null
}
