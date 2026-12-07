import { Panel, PanelHeader } from '@core/components/Panel'
import { ChoiceInput, SwitchRow } from '@core/components/ChoiceInput'
import React, { useLayoutEffect, useRef, useState } from 'react'
import { Link, usePage } from '@inertiajs/react'
import { Glyph } from '@core/components/Glyph'
import { Callout } from '@core/components/Callout'
import { Button } from '@core/components/Button'
import { DataHead } from '@core/components/DataHead'
import { Select } from '@core/components/Select'
import { Field } from '@core/components/Field'
import { useConfirm } from '@core/components/ConfirmDialog'
import { focusFirstError, usePageForm } from '@core/lib/form'
import { applyDisplayPreferences, TEXT_SIZES, textSizePixels } from '@core/lib/displayPreferences'
import { useFormat, useT } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { RegionalFields } from '@core/components/RegionalFields'
import { resetDockPosition } from '@core/layouts/shell/useDockPosition'
import type { PageProps, SharedProps } from '@core/types/page'
import type { WorkspaceSettingsProps } from '@core/types/generated'
import './Settings.css'

const groups = [
  { id: 'appearance', label: 'core.appearance' },
  { id: 'launcher', label: 'core.home_launcher' },
  { id: 'rail', label: 'core.home_side_panel' },
  { id: 'dock', label: 'core.dock_and_sidebar' },
  { id: 'region', label: 'core.region_title' },
  { id: 'lists', label: 'core.lists_and_motion' },
] as const
type SettingsGroup = typeof groups[number]['id']

export default function Settings({
  settings: initialSettings,
  tileSizes = [],
  columnOptions = [],
  themes = [],
  densities = [],
  arranged = false,
  minHomeApps = 3,
  maxHomeApps = 18,
  maxDockApps = 8,
}: PageProps<WorkspaceSettingsProps>) {
  const page = usePage<SharedProps>()
  const { csrf_token, message } = page.props
  const confirm = useConfirm()
  const feedbackRef = useRef<HTMLDivElement>(null)
  const formRef = useRef<HTMLFormElement>(null)
  const pendingError = useRef<HTMLElement | null>(null)
  const [activeGroup, setActiveGroup] = useState<SettingsGroup>(() => typeof window !== 'undefined' && new URLSearchParams(window.location.search).get('section') === 'lists' ? 'lists' : 'appearance')
  const [errorAttempt, setErrorAttempt] = useState(0)

  const form = usePageForm({
    theme: initialSettings.theme || 'system',
    tile_size: initialSettings.tile_size || 'comfortable',
    columns: String(initialSettings.columns ?? 0),
    home_apps: initialSettings.home_apps ?? 8,
    tile_labels: initialSettings.tile_labels ?? true,
    arrange: initialSettings.arrange ?? true,
    show_overview: initialSettings.show_overview ?? true,
    show_updates: initialSettings.show_updates ?? true,
    show_recent: initialSettings.show_recent ?? true,
    show_dock: initialSettings.show_dock ?? true,
    dock_apps: initialSettings.dock_apps ?? 3,
    show_pinned: initialSettings.show_pinned ?? true,
    density: initialSettings.density || 'standard',
    text_size: String(initialSettings.text_size ?? 100),
    high_contrast: initialSettings.high_contrast ?? false,
    focus_outline: initialSettings.focus_outline ?? false,
    underline_links: initialSettings.underline_links ?? false,
    reduce_motion: initialSettings.reduce_motion ?? false,
    language: initialSettings.language ?? '',
    time_zone: initialSettings.time_zone ?? '',
    date_format: initialSettings.date_format ?? '',
    number_format: initialSettings.number_format ?? '',
    week_start: String(initialSettings.week_start ?? 0),
  })
  const t = useT()
  const format = useFormat()

  const formValues = form.data
  const errorSignature = JSON.stringify(form.errors)
  // Preview immediately, but restore persisted settings on leaving the page.
  const persistedDisplay = useRef(initialSettings)
  persistedDisplay.current = initialSettings
  useLayoutEffect(() => {
    applyDisplayPreferences({density:formValues.density,textSize:Number(formValues.text_size),highContrast:formValues.high_contrast,focusOutline:formValues.focus_outline,underlineLinks:formValues.underline_links,reduceMotion:formValues.reduce_motion,theme:formValues.theme})
  }, [formValues.density,formValues.text_size,formValues.high_contrast,formValues.focus_outline,formValues.underline_links,formValues.reduce_motion,formValues.theme])
  useLayoutEffect(() => () => {
    const saved = persistedDisplay.current
    applyDisplayPreferences({density:saved.density,textSize:saved.text_size,highContrast:saved.high_contrast,focusOutline:saved.focus_outline,underlineLinks:saved.underline_links,reduceMotion:saved.reduce_motion,theme:saved.theme})
  }, [])


  // Reveal the owning panel before the shared form helper focuses its error.
  useLayoutEffect(() => {
    const invalid = formRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]') ?? null
    pendingError.current = invalid
    if (!invalid) {
      if (message) feedbackRef.current?.focus()
      return
    }
    const panel = invalid.closest('[role="tabpanel"]')
    const group = groups.find(group => panel?.id === `settings-panel-${group.id}`)
    if (group) setActiveGroup(group.id)
  }, [errorSignature, message, errorAttempt])
  useLayoutEffect(() => {
    if (pendingError.current && !pendingError.current.closest('[hidden]') && formRef.current) {
      pendingError.current = null
      focusFirstError(formRef.current)
    }
  }, [activeGroup, errorSignature, message, errorAttempt])

  const handleTabKey = (event: React.KeyboardEvent<HTMLButtonElement>, index: number) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return
    const destinations: Record<string, number> = {
      ArrowRight: (index + 1) % groups.length,
      ArrowLeft: (index + groups.length - 1) % groups.length,
      Home: 0,
      End: groups.length - 1,
    }
    const next = destinations[event.key]
    if (next === undefined) return
    event.preventDefault()
    const group = groups[next]!
    setActiveGroup(group.id)
    document.getElementById(`settings-tab-${group.id}`)?.focus()
  }

  const handleTextChange = (
    e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>,
  ) => {
    const { name, value } = e.target
    form.setData(name as keyof typeof formValues, value)
  }

  const handleCheckboxChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const { name, checked } = e.target
    form.setData(name as keyof typeof formValues, checked)
  }

  const handleSave = (e: React.FormEvent) => {
    e.preventDefault()
    form.transform(data => data)
    form.submit('post', routes.workspace.settings.update.url(), {
      onError: () => setErrorAttempt(attempt => attempt + 1),
    })
  }

  const handleResetOrder = async () => {
    const ok = await confirm({
      title: t('core.reset_app_order'),
      message: t('core.return_your_launcher_to_the_standard'),
      confirmLabel: t('core.reset_order'),
      intent: 'warning',
    })
    if (ok) {
      form.transform(() => ({ reset: 'order' }))
      form.post(routes.workspace.settings.update.url())
    }
  }

  // The dock's place is a per-browser convenience (ui.dock.position), not a saved setting.
  const [dockReset, setDockReset] = useState(false)
  const handleResetDock = () => {
    resetDockPosition()
    setDockReset(true)
  }

  const handleResetAll = async () => {
    const ok = await confirm({
      title: t('core.reset_to_defaults'),
      message:
        t('core.reset_every_workspace_setting_including_your'),
      confirmLabel: t('core.reset_all'),
      intent: 'danger',
    })
    if (ok) {
      form.transform(() => ({ reset: 'all' }))
      form.post(routes.workspace.settings.update.url())
    }
  }

  return (
    <div className="ui-ws-page ui-settings">
      <DataHead
        glyph="settings"
        tone="stone"
        title={t('core.workspace_settings')}
        description={t('core.organise_your_workspace_how_apps_appear')}
        help={{
          title: t('core.about_workspace_settings'),
          body: t('core.these_preferences_belong_to_your_account'),
        }}
      />

      <div className="ui-settings-tabs" role="tablist" aria-label={t('core.sections')}>
        {groups.map((group, index) => (
          <Button key={group.id} type="button" variant="tab" role="tab"
            id={`settings-tab-${group.id}`} aria-controls={`settings-panel-${group.id}`}
            aria-selected={activeGroup === group.id} tabIndex={activeGroup === group.id ? 0 : -1}
            onClick={() => setActiveGroup(group.id)} onKeyDown={event => handleTabKey(event, index)}>
            {t(group.label)}
          </Button>
        ))}
      </div>

      <form
        className="ui-form"
        ref={formRef}
        id="settings-form"
        method="post"
        action={routes.workspace.settings.update.url()}
        noValidate
        onSubmit={handleSave}
      >
        <input type="hidden" name="_token" value={csrf_token} />
        {message && <Callout tone="danger" message={message} tabIndex={-1} ref={feedbackRef} />}

        <div className="ui-settings-panels">
          {/* Appearance */}
          <Panel role="tabpanel" id="settings-panel-appearance" aria-labelledby="settings-tab-appearance" hidden={activeGroup !== 'appearance'}>
            <PanelHeader titleId="appearance-title" glyph="light-mode" title={t('core.appearance')} description={t('core.choose_a_colour_theme_or_follow')} focusable />
            <fieldset
              className="ui-settings-field"
              aria-invalid={form.errors.theme ? true : undefined}
              aria-describedby={form.errors.theme ? 'theme-error' : undefined}
              tabIndex={form.errors.theme ? -1 : undefined}
            >
              <legend>{t('core.theme')}</legend>
              <div className="ui-theme-cards">
                {themes.map((theme) => (
                  <label
                    key={theme.value}
                    className="ui-theme-card"
                    data-theme-preview={theme.value}
                  >
                    <ChoiceInput
                      type="radio"
                      name="theme"
                      value={theme.value}
                      checked={formValues.theme === theme.value}
                      onChange={handleTextChange}
                      aria-describedby={form.errors.theme ? 'theme-error' : undefined}
                    />
                    <span className="ui-theme-swatch" aria-hidden="true">
                      <i />
                      <i />
                      <i />
                    </span>
                    <span className="ui-theme-name">
                      <Glyph name={theme.glyph} />
                      {theme.label}
                    </span>
                  </label>
                ))}
              </div>
              <p className="ui-error" id="theme-error" hidden={!form.errors.theme}>{form.errors.theme}</p>
            </fieldset>
          </Panel>

          {/* Home launcher */}
          <Panel role="tabpanel" id="settings-panel-launcher" aria-labelledby="settings-tab-launcher" hidden={activeGroup !== 'launcher'}>
            <PanelHeader titleId="launcher-title" glyph="apps" title={t('core.home_launcher')} description={t('core.the_app_grid_on_your_home')} focusable />
            <fieldset
              className="ui-settings-field"
              aria-invalid={form.errors.tile_size ? true : undefined}
              aria-describedby={form.errors.tile_size ? 'tile_size-error' : undefined}
              tabIndex={form.errors.tile_size ? -1 : undefined}
            >
              <legend>{t('core.app_size')}</legend>
              <div className="ui-segmented">
                {tileSizes.map((size) => (
                  <label key={size.value}>
                    <ChoiceInput
                      type="radio"
                      name="tile_size"
                      value={size.value}
                      checked={formValues.tile_size === size.value}
                      onChange={handleTextChange}
                      aria-describedby={form.errors.tile_size ? 'tile_size-error' : undefined}
                    />
                    <span>{size.label}</span>
                  </label>
                ))}
              </div>
              <p className="ui-error" id="tile_size-error" hidden={!form.errors.tile_size}>{form.errors.tile_size}</p>
            </fieldset>
            <div className="ui-form-grid">
              <Select
                id="columns"
                name="columns"
                label={t('core.columns')}
                value={formValues.columns}
                error={form.errors.columns}
                onChange={handleTextChange}
                options={columnOptions.map((opt) => ({
                  value: opt.value,
                  label: opt.label,
                }))}
              />
              <Field
                id="home_apps"
                name="home_apps"
                label={t('core.apps_on_home')}
                type="number"
                min={minHomeApps}
                max={maxHomeApps}
                value={formValues.home_apps}
                error={form.errors.home_apps}
                help={`${t('core.the_rest_stay_under_more_apps')} ${t('core.settings_and_list_join', { first: minHomeApps, second: maxHomeApps })}.`}
                onChange={handleTextChange}
              />
            </div>
            <SwitchRow
              name="tile_labels"
              label={t('core.show_app_names')}
              hint={t('core.turn_off_for_an_icon_only')}
              checked={formValues.tile_labels}
              error={form.errors.tile_labels}
              onChange={handleCheckboxChange}
            />
            <SwitchRow
              name="arrange"
              label={t('core.allow_arranging_apps')}
              hint={t('core.drag_apps_into_your_own_order')}
              checked={formValues.arrange}
              error={form.errors.arrange}
              onChange={handleCheckboxChange}
            />
            <div className="ui-settings-actions">
              {formValues.arrange && (
                <Link
                  className="ui-button"
                  data-size="small"
                  href={routes.workspace.home.url({}, { query: { arrange: 1 } })}
                >
                  <Glyph name="apps" />
                  {t('core.arrange_apps_now')}
                </Link>
              )}
              {arranged && (
                <Button size="small" emphasis="ghost"
                  type="button"
                  onClick={handleResetOrder}
                >
                  <Glyph name="sync" />
                  <span>{t('core.reset_app_order')}</span>
                </Button>
              )}
            </div>
          </Panel>

          {/* Home side panel */}
          <Panel role="tabpanel" id="settings-panel-rail" aria-labelledby="settings-tab-rail" hidden={activeGroup !== 'rail'}>
            <PanelHeader titleId="rail-title" glyph="overview" title={t('core.home_side_panel')} description={t('core.choose_what_appears_beside_your_apps')} focusable />
            <SwitchRow
              name="show_overview"
              label={t('core.overview')}
              hint={t('core.live_figures_for_your_role_2')}
              checked={formValues.show_overview}
              error={form.errors.show_overview}
              onChange={handleCheckboxChange}
            />
            <SwitchRow
              name="show_updates"
              label={t('core.updates')}
              hint={t('core.recent_changes_you_can_see')}
              checked={formValues.show_updates}
              error={form.errors.show_updates}
              onChange={handleCheckboxChange}
            />
            <SwitchRow
              name="show_recent"
              label={t('core.recent_visits')}
              hint={t('core.workspaces_you_opened_lately')}
              checked={formValues.show_recent}
              error={form.errors.show_recent}
              onChange={handleCheckboxChange}
            />
          </Panel>

          {/* Dock and sidebar */}
          <Panel role="tabpanel" id="settings-panel-dock" aria-labelledby="settings-tab-dock" hidden={activeGroup !== 'dock'}>
            <PanelHeader titleId="dock-title" glyph="pin" title={t('core.dock_and_sidebar')} description={t('core.the_floating_dock_at_the_bottom')} focusable />
            <SwitchRow
              name="show_dock"
              label={t('core.show_the_dock')}
              hint={t('core.quick_search_and_your_pinned_apps')}
              checked={formValues.show_dock}
              error={form.errors.show_dock}
              onChange={handleCheckboxChange}
            />
            <Field
              className="ui-settings-inline"
              id="dock_apps"
              name="dock_apps"
              label={t('core.pinned_apps_in_the_dock')}
              type="number"
              min={0}
              max={maxDockApps}
              value={formValues.dock_apps}
              error={form.errors.dock_apps}
              help={`${t('core.up_to')} ${maxDockApps}. ${t('core.pin_from_all_apps')}`}
              onChange={handleTextChange}
            />
            <SwitchRow
              name="show_pinned"
              label={t('core.show_pinned_spaces_in_the_sidebar')}
              hint={t('core.collapse_the_sidebar_itself_with_the')}
              checked={formValues.show_pinned}
              error={form.errors.show_pinned}
              onChange={handleCheckboxChange}
            />
            <div className="ui-settings-actions">
              <Button size="small" emphasis="ghost"
                type="button"
                onClick={handleResetDock}
              >
                <Glyph name="sync" />
                <span>{t('core.reset_dock_position')}</span>
              </Button>
              <span className="ui-help" role="status">
                {dockReset ? t('core.dock_reset') : ''}
              </span>
            </div>
          </Panel>

          {/* Language and region */}
          <Panel role="tabpanel" id="settings-panel-region" aria-labelledby="settings-tab-region" hidden={activeGroup !== 'region'}>
            <PanelHeader titleId="region-title" glyph="globe" title={t('core.region_title')} description={t('core.region_intro')} focusable />
            <RegionalFields values={formValues} errors={form.errors} onChange={handleTextChange} idPrefix="settings" />
          </Panel>

          {/* Lists and motion */}
          <Panel role="tabpanel" id="settings-panel-lists" aria-labelledby="settings-tab-lists" hidden={activeGroup !== 'lists'}>
            <PanelHeader titleId="lists-title" glyph="density" title={t('core.lists_and_motion')} description={t('core.defaults_for_tables_across_workspaces')} focusable />
            <fieldset
              className="ui-settings-field"
              aria-invalid={form.errors.density ? true : undefined}
              aria-describedby={`density-help${form.errors.density ? ' density-error' : ''}`}
              tabIndex={form.errors.density ? -1 : undefined}
            >
              <legend>{t('core.row_spacing')}</legend>
              <div className="ui-segmented">
                {densities.map((d) => (
                  <label key={d.value}>
                    <ChoiceInput
                      type="radio"
                      name="density"
                      value={d.value}
                      checked={formValues.density === d.value}
                      onChange={handleTextChange}
                      aria-describedby={`density-help${form.errors.density ? ' density-error' : ''}`}
                    />
                    <span>{d.label}</span>
                  </label>
                ))}
              </div>
              <p className="ui-help" id="density-help">
                {t('core.a_tables_own_density_menu_still')}
              </p>
              <p className="ui-error" id="density-error" hidden={!form.errors.density}>{form.errors.density}</p>
            </fieldset>
            <Select id="text_size" name="text_size" label={t('core.display_text_size')} value={formValues.text_size} onChange={handleTextChange}
              options={TEXT_SIZES.map(size => ({value:String(size),label:t('core.display_text_size_option',{percent:format.number(size),pixels:format.number(textSizePixels(size),{maximumFractionDigits:1})})}))} />
            <SwitchRow name="high_contrast" label={t('core.display_high_contrast')} checked={formValues.high_contrast} error={form.errors.high_contrast} onChange={handleCheckboxChange} />
            <SwitchRow name="focus_outline" label={t('core.display_focus_outline')} checked={formValues.focus_outline} error={form.errors.focus_outline} onChange={handleCheckboxChange} />
            <SwitchRow name="underline_links" label={t('core.display_underline_links')} checked={formValues.underline_links} error={form.errors.underline_links} onChange={handleCheckboxChange} />
            <div className="ui-form-actions">
              <Button type="button" onClick={() => setActiveGroup('appearance')}>{t('core.theme')}</Button>
              <Button type="button" onClick={() => setActiveGroup('region')}>{t('core.region_language')}</Button>
            </div>
            <SwitchRow
              name="reduce_motion"
              label={t('core.reduce_motion')}
              hint={t('core.turn_off_sliding_and_lifting_animations')}
              checked={formValues.reduce_motion}
              error={form.errors.reduce_motion}
              onChange={handleCheckboxChange}
            />
          </Panel>
        </div>

        <div className="ui-form-actions ui-settings-footer">
          <Button
            type="submit"
            emphasis="solid"
            glyph="save"
            label={t('core.save_settings')}
            busy={t('core.saving')}
            isBusy={form.processing}
          />
          <Button
            type="button"
            emphasis="ghost"
            glyph="sync"
            label={t('core.reset_to_defaults')}
            onClick={handleResetAll}
          />
        </div>
      </form>
    </div>
  )
}
