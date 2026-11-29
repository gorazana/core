import { t } from '@core/lib/i18n'
import { Glyph } from '../Glyph'
import { SearchField } from '../SearchField/SearchField'
import { FilterChips } from './FilterChips'
import type { DataTableSort } from '../DataTable'
import type { Pager, RegisterView } from '@core/types/generated'

export function registerSort(view: RegisterView | undefined, pager: Pager): DataTableSort | undefined {
  if (!view) return undefined
  return {
    key: view.sort, desc: view.desc,
    href: key => {
      if (!view.columns.some(c => c.key === key)) return ''
      return registerHref(pager, {r_sort:key,r_desc:view.sort === key && !view.desc ? '1' : undefined})
    },
  }
}

function registerHref(pager: Pager, changes: Record<string,string|undefined>) {
  const params = new URLSearchParams(pager.hidden)
  params.delete('page')
  params.set('per_page',String(pager.perPage))
  for (const [key,value] of Object.entries(changes)) {
    if(value) params.set(key,value)
    else params.delete(key)
  }
  return pager.path + '?' + params.toString()
}

export function RegisterFilters({ view, form }: { view?: RegisterView; form: string }) {
  if (!view?.columns.length) return null
  const count = Object.keys(view.params).filter(key => !['r_sort','r_desc'].includes(key)).length
  return <details className="ui-toolbar-menu ui-menu" data-ws-menu>
    <summary className="ui-toolbar-button" aria-label={t('core.register_filters')}><Glyph name="filter" />{t('core.register_filters')}{count > 0 && <span className="ui-chip">{count}</span>}</summary>
    <div className="ui-menu-panel ui-menu-panel-end ui-register-filters">
      {view.columns.map(col => <fieldset key={JSON.stringify([col.key, view.params['r_'+col.key], view.params['rf_'+col.key], view.params['rt_'+col.key]])} className="ui-menu-group">
        <legend className="ui-menu-heading">{col.label}</legend>
        {col.kind === 'date' ? <>
          <label>{t('core.register_from',{label:col.label})}<input type="date" className="ui-field" name={'rf_'+col.key} form={form} defaultValue={view.params['rf_'+col.key] ?? ''} /></label>
          <label>{t('core.register_to',{label:col.label})}<input type="date" className="ui-field" name={'rt_'+col.key} form={form} defaultValue={view.params['rt_'+col.key] ?? ''} /></label>
        </> : col.kind === 'choice' ? <select className="ui-field" aria-label={col.label} form={form} name={'r_'+col.key} defaultValue={view.params['r_'+col.key] ?? ''}>
          <option value="">{t('core.register_any')}</option>
          {col.options?.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
        </select> : <SearchField id={form+'-r-'+col.key} label={col.label} variant="bare" labelClassName="ui-sr-only" className="ui-field" maxLength={100} form={form} name={'r_'+col.key} defaultValue={view.params['r_'+col.key] ?? ''} />}
      </fieldset>)}
      <div className="ui-menu-actions"><button className="ui-button" type="submit" form={form} data-emphasis="solid">{t('core.register_apply')}</button></div>
    </div>
  </details>
}

export function registerHidden(view: RegisterView | undefined, perPage: number) {
  return {per_page:perPage, ...(view?.sort ? {r_sort:view.sort, ...(view.desc ? {r_desc:'1'} : {})} : {})}
}

export function RegisterChips({view,pager}: {view?:RegisterView;pager:Pager}) {
  const chips = (view?.columns ?? []).flatMap(col => {
    const keys = col.kind === 'date' ? ['rf_'+col.key,'rt_'+col.key] : ['r_'+col.key]
    return keys.flatMap(key => {
      const value = view?.params[key]
      if(!value) return []
      const label = key.startsWith('rf_') ? t('core.register_from',{label:col.label}) : key.startsWith('rt_') ? t('core.register_to',{label:col.label}) : col.label
      return [{label:label+': '+(col.options?.find(option => option.value === value)?.label ?? value),href:registerHref(pager,{[key]:undefined})}]
    })
  })
  if (view?.sort) chips.push({label:t('core.sort_by_label',{label:view.columns.find(c=>c.key===view.sort)?.label ?? view.sort}),href:registerHref(pager,{r_sort:undefined,r_desc:undefined})})
  return <FilterChips chips={chips}/>
}
