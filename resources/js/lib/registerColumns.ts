import { t } from './messages'
import type { DataTableColumn } from '../components/DataTable'

const keys = new Set(['first_name', 'middle_name', 'last_name', 'person_number', 'birth_date', 'birth_place', 'gender', 'units'])

export function registerColumns<Row extends { person_fields?: Record<string, string> }>(available: string[] | undefined): DataTableColumn<Row>[] {
  return (available ?? []).filter(key => keys.has(key)).map(key => ({
    key: 'person-' + key,
    label: t('core.register_' + key),
    hideable: true,
    sortable: true,
    defaultHidden: true,
    render: row => row.person_fields?.[key] || '—',
  }))
}
