import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  render,
  screen,
  within,
  cleanup,
  waitFor,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createInstance } from 'i18next'
import { I18nextProvider } from 'react-i18next'
import { afterEach, expect, it, vi } from 'vitest'

import zh from '@/i18n/locales/zh.json'
import { api } from '@/lib/http-client'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { RegistrationRiskSection } from '../registration-risk-section'

const rules = {
  same_source: 3,
  multiple_sources: 5,
  hourly_volume: 5,
  cooldown_minutes: 10,
}
const response = { success: true, data: { rules, alerts: [] } }
afterEach(() => {
  cleanup()
  document.body.replaceChildren()
  vi.restoreAllMocks()
})

async function mount() {
  const i18n = createInstance()
  await i18n.init({
    lng: 'en',
    resources: { en: { translation: {} }, zh },
    fallbackLng: 'en',
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: 0 } },
  })
  const actions = document.createElement('div')
  document.body.append(actions)
  render(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={client}>
        <SettingsPageProvider actionsContainer={actions}>
          <RegistrationRiskSection />
        </SettingsPageProvider>
      </QueryClientProvider>
    </I18nextProvider>
  )
  return { user: userEvent.setup(), i18n }
}

it('validates alert thresholds before confirmation and keeps the saved value after refresh', async () => {
  const updated = { ...rules, same_source: 6 }
  const get = vi.spyOn(api, 'get').mockResolvedValue({ data: response })
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValue({ data: { success: true, data: updated } })
  const { user } = await mount()
  const input = await screen.findByRole('spinbutton', {
    name: 'Same source in 10 minutes',
  })
  expect(screen.getByText('No registration alerts')).toBeVisible()
  await user.clear(input)
  await user.type(input, '1')
  await user.click(screen.getByRole('button', { name: 'Save Changes' }))
  expect(
    await screen.findByText('Enter a whole number from 2 to 256')
  ).toBeVisible()
  expect(put).not.toHaveBeenCalled()
  await user.clear(input)
  await user.type(input, '6')
  await user.click(screen.getByRole('button', { name: 'Save Changes' }))
  const dialog = await screen.findByRole('alertdialog')
  expect(dialog).toHaveTextContent('3 → 6')
  get.mockResolvedValue({
    data: { success: true, data: { rules: updated, alerts: [] } },
  })
  await user.click(within(dialog).getByRole('button', { name: 'Save Changes' }))
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith('/api/option/registration-risk', {
      rules: updated,
      previous: rules,
    })
  )
  await waitFor(() =>
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument()
  )
  expect(input).toHaveValue(6)
})

it('shows the original threshold, keeps dirty fields on refresh and rejects business errors', async () => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: {
      success: true,
      data: {
        rules,
        alerts: [
          {
            timestamp: 1700000000000,
            user_id: 87,
            rule: 'same_source',
            threshold: 2,
            recent: 4,
            hour: 5,
            sources: 2,
            same_source: 2,
            same_domain: 1,
            capped: false,
          },
        ],
      },
    },
  })
  vi.spyOn(api, 'put').mockResolvedValue({
    data: { success: false, message: 'Failed to update settings' },
  })
  const { user, i18n } = await mount()
  expect(await screen.findByText('2 / 2')).toBeVisible()
  const input = screen.getByRole('spinbutton', {
    name: 'All signups in 1 hour',
  })
  await user.clear(input)
  await user.type(input, '8')
  await user.click(screen.getByRole('button', { name: 'Refresh' }))
  await user.click(screen.getByRole('button', { name: 'Save Changes' }))
  await user.click(
    within(await screen.findByRole('alertdialog')).getByRole('button', {
      name: 'Save Changes',
    })
  )
  expect(await screen.findByText('Failed to update settings')).toBeVisible()
  expect(input).toHaveValue(8)
  await i18n.changeLanguage('zh')
  expect(await screen.findByText('近期注册提醒')).toBeVisible()
})
