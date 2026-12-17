import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'
import { useAuthStore, type AuthBundle } from '@/stores/auth-store'

import { CanvasSignIn } from '../components/canvas-sign-in'

const flow = 'a'.repeat(64)
const bundle: AuthBundle = {
  access_token: 'local-test-login',
  token_type: 'Bearer',
  access_expires_at: 9999999999,
  user: { id: 52, username: 'canvas-user', role: 1 },
  session: {
    sid: 'test-canvas-session',
    current: true,
    login_method: 'canvas_registration',
    ip: '',
    user_agent: '',
    created_at: 1,
    last_active_at: 1,
    expires_at: 9999999999,
  },
}
function openHandoff() {
  const root = createRootRoute({ component: Outlet })
  const routes = [
    createRoute({
      getParentRoute: () => root,
      path: '/sign-in',
      component: () => <CanvasSignIn flow={flow} />,
    }),
    createRoute({
      getParentRoute: () => root,
      path: '/keys',
      component: () => <div>Keys destination</div>,
    }),
    createRoute({
      getParentRoute: () => root,
      path: '/dashboard',
      component: () => <div>Current account</div>,
    }),
    createRoute({
      getParentRoute: () => root,
      path: '/otp',
      component: () => <div>Additional verification</div>,
    }),
  ]
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: ['/sign-in'] }),
  })
  render(
    <StrictMode>
      <RouterProvider router={router} />
    </StrictMode>
  )
}
beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  useAuthStore.getState().auth.reset('complete')
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  useAuthStore.getState().auth.reset('idle')
})
it('exchanges once in StrictMode and lands on keys', async () => {
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: true, data: bundle } })
  openHandoff()
  await screen.findByText('Keys destination')
  expect(post).toHaveBeenCalledTimes(1)
  expect(post).toHaveBeenCalledWith(
    '/api/user/auth/canvas/exchange',
    { canvas: flow },
    expect.objectContaining({ skipAuthRefresh: true })
  )
  expect(useAuthStore.getState().auth.user?.id).toBe(52)
})
it('does not exchange or sign out the current session on cancel', async () => {
  const post = vi.spyOn(api, 'post')
  useAuthStore.getState().auth.setBundle(bundle)
  openHandoff()
  await userEvent
    .setup()
    .click(await screen.findByRole('button', { name: 'Cancel' }))
  await screen.findByText('Current account')
  expect(post).not.toHaveBeenCalled()
  expect(useAuthStore.getState().auth.session?.sid).toBe(bundle.session.sid)
})
it('does not automatically retry an expired handoff', async () => {
  const post = vi
    .spyOn(api, 'post')
    .mockResolvedValue({ data: { success: false } })
  openHandoff()
  await screen.findByRole('alert')
  expect(post).toHaveBeenCalledTimes(1)
  expect(useAuthStore.getState().auth.user).toBeNull()
})
it('keeps the keys destination when an additional factor is required', async () => {
  vi.spyOn(api, 'post').mockResolvedValue({
    data: {
      success: true,
      data: {
        require_verification: true,
        flow_token: 'local-challenge',
        expires_at: 9999999999,
        methods: [{ method: '2fa', available: true }],
      },
    },
  })
  openHandoff()
  await screen.findByText('Additional verification')
  expect(useAuthStore.getState().auth.user).toBeNull()
  expect(
    useAuthStore.getState().auth.pendingLoginVerification?.redirectTo
  ).toBe('/keys')
})
