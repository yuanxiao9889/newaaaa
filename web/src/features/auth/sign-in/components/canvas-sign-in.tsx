import { useNavigate } from '@tanstack/react-router'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Button } from '@/components/ui/button'
import { exchangeCanvasRegistration } from '@/features/auth/api'
import { useAuthRedirect } from '@/features/auth/hooks/use-auth-redirect'
import { useAuthStore } from '@/stores/auth-store'

export function CanvasSignIn({ flow }: { flow: string }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { handleLoginResult } = useAuthRedirect()
  const current = useAuthStore((state) => state.auth.user)
  const sid = useAuthStore((state) => state.auth.session?.sid)
  const started = useRef(false)
  const [status, setStatus] = useState<'ready' | 'busy' | 'failed'>('ready')

  const exchange = useCallback(async () => {
    // Strict Mode and rerenders must not spend a grant twice.
    if (started.current) return
    started.current = true
    setStatus('busy')
    try {
      const result = await exchangeCanvasRegistration(flow, sid)
      await handleLoginResult(result, '/keys')
    } catch {
      setStatus('failed')
    }
  }, [flow, sid, handleLoginResult])

  useEffect(() => {
    if (!current && !sid) void exchange()
  }, [current, sid, exchange])

  if (status === 'failed') {
    return (
      <>
        <p role='alert'>{t('Login flow expired. Please sign in again.')}</p>
        <Button
          onClick={() =>
            window.location.replace(
              current ? '/dashboard' : '/sign-in?redirect=%2Fkeys'
            )
          }
        >
          {current ? t('Back to Dashboard') : t('Sign in')}
        </Button>
      </>
    )
  }
  if (current && status === 'ready') {
    return (
      <ConfirmDialog
        open
        title={t('Switch account')}
        desc={t(
          'Sign out of {{name}} and continue with the new canvas account?',
          { name: current.username }
        )}
        confirmText={t('Continue')}
        handleConfirm={() => void exchange()}
        onOpenChange={(open) => {
          if (!open) void navigate({ to: '/dashboard', replace: true })
        }}
      />
    )
  }
  return <p role='status'>{t('Loading...')}</p>
}
