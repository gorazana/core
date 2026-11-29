import { t } from '@core/lib/i18n'
import {
  createContext,
  useContext,
  useState,
  useRef,
  useCallback,
  useEffect,
  type ReactNode,
} from 'react'

export interface ConfirmOptions {
  title?: string
  message: string
  confirmLabel?: string
  cancelLabel?: string
  intent?: 'danger' | 'brand' | 'warning' | string
}

export type ConfirmFn = (options: ConfirmOptions | string) => Promise<boolean>

const ConfirmContext = createContext<ConfirmFn | null>(null)

export function useConfirm(): ConfirmFn {
  const fn = useContext(ConfirmContext)
  if (!fn) {
    throw new Error('useConfirm must be used within a ConfirmProvider')
  }
  return fn
}

export interface ConfirmDialogProps {
  open?: boolean
  title?: string
  message?: string
  confirmLabel?: string
  cancelLabel?: string
  intent?: string
  onConfirm?: () => void
  onCancel?: () => void
}

export function ConfirmDialog({
  open = false,
  title = t('core.please_confirm'),
  message = '',
  confirmLabel = t('core.confirm'),
  cancelLabel = t('core.cancel'),
  intent = 'danger',
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const programmaticCloses = useRef(0)

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) return

    if (open) {
      if (!dialog.open) {
        if (typeof dialog.showModal === 'function') {
          dialog.showModal()
        } else {
          dialog.setAttribute('open', '')
        }
      }
    } else {
      if (dialog.open) {
        if (typeof dialog.close === 'function') {
          // This request is already settled. Its queued native close event
          // must not cancel another request that opens before delivery.
          programmaticCloses.current += 1
          dialog.close()
        } else {
          dialog.removeAttribute('open')
        }
      }
    }
  }, [open])

  return (
    <dialog
      className="ui-confirm"
      id="workspace-confirm"
      aria-labelledby="confirm-title"
      aria-describedby="confirm-message"
      ref={dialogRef}
      onClose={() => {
        if (programmaticCloses.current > 0) {
          programmaticCloses.current -= 1
          return
        }
        onCancel?.()
      }}
    >
      <form
        method="dialog"
        onSubmit={(e) => {
          e.preventDefault()
        }}
      >
        <h2 id="confirm-title">{title}</h2>
        <p id="confirm-message" data-confirm-message>
          {message}
        </p>
        <div className="ui-confirm-actions">
          <button
            className="ui-button"
            type="button"
            value="cancel"
            data-emphasis="ghost"
            onClick={onCancel}
          >
            {cancelLabel}
          </button>
          <button
            className="ui-button"
            type="button"
            value="confirm"
            data-intent={intent}
            data-confirm-accept
            onClick={onConfirm}
          >
            {confirmLabel}
          </button>
        </div>
      </form>
    </dialog>
  )
}

interface ConfirmState extends ConfirmOptions {
  open: boolean
}

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<ConfirmState>({
    open: false,
    message: '',
  })
  const resolverRef = useRef<((value: boolean) => void) | null>(null)

  const confirm = useCallback<ConfirmFn>((options) => {
    return new Promise<boolean>((resolve) => {
      resolverRef.current = resolve
      if (typeof options === 'string') {
        setState({
          open: true,
          message: options,
        })
      } else {
        setState({
          open: true,
          ...options,
        })
      }
    })
  }, [])

  const handleConfirm = () => {
    setState((prev) => ({ ...prev, open: false }))
    if (resolverRef.current) {
      resolverRef.current(true)
      resolverRef.current = null
    }
  }

  const handleCancel = () => {
    setState((prev) => ({ ...prev, open: false }))
    if (resolverRef.current) {
      resolverRef.current(false)
      resolverRef.current = null
    }
  }

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      <ConfirmDialog
        open={state.open}
        title={state.title}
        message={state.message}
        confirmLabel={state.confirmLabel}
        cancelLabel={state.cancelLabel}
        intent={state.intent}
        onConfirm={handleConfirm}
        onCancel={handleCancel}
      />
    </ConfirmContext.Provider>
  )
}
