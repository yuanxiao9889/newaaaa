/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterContextProvider,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { beforeEach, describe, expect, test, vi } from 'vitest'

import { Form } from '@/components/ui/form'
import { api } from '@/lib/api'

import {
  CHANNEL_TYPE_NEW_API,
  CHANNEL_TYPE_SUB2API,
  CHANNEL_TYPE_TASK_PLUGIN,
} from '../../constants'
import { CHANNEL_TYPE_ADVANCED_CUSTOM } from '../../lib/advanced-custom'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
  transformFormDataToUpdatePayload,
  type ChannelFormValues,
} from '../../lib/channel-form'
import { channelSchema } from '../../types'
import { ChannelQuickOptions } from '../channel-quick-options'
import { BatchAutoSwitchDialog } from '../dialogs/batch-auto-switch-dialog'
import type { PassthroughKind } from '../dialogs/passthrough-warning-dialog'

type HarnessProps = {
  channelType?: number
  layout?: 'stacked' | 'inline'
  values?: Partial<ChannelFormValues>
  confirm: (kind: PassthroughKind) => Promise<boolean>
  onSave?: (values: ChannelFormValues) => void
  disabled?: boolean
}

function QuickOptionsHarness(props: HarnessProps) {
  const channelType = props.channelType ?? 1
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { queries: { retry: false } } })
  )
  const [router] = useState(() =>
    createRouter({
      routeTree: createRootRoute(),
      history: createMemoryHistory({ initialEntries: ['/'] }),
    })
  )
  const form = useForm<ChannelFormValues>({
    defaultValues: {
      ...CHANNEL_FORM_DEFAULT_VALUES,
      type: channelType,
      ...props.values,
    },
  })
  return (
    <QueryClientProvider client={client}>
      <RouterContextProvider router={router}>
        <Form {...form}>
          <form
            onSubmit={form.handleSubmit((values) => props.onSave?.(values))}
          >
            <ChannelQuickOptions
              channelType={channelType}
              sensitiveLocked={false}
              disabled={props.disabled ?? false}
              layout={props.layout}
              confirmEnablePassthrough={props.confirm}
            />
            <button type='submit'>Save</button>
            <button
              type='button'
              onClick={() => form.reset(CHANNEL_FORM_DEFAULT_VALUES)}
            >
              Reset
            </button>
          </form>
        </Form>
      </RouterContextProvider>
    </QueryClientProvider>
  )
}

const HEADERS_SWITCH = { name: 'Pass Through Request Headers' }
const BODY_SWITCH = { name: 'Pass Through Body' }

beforeEach(() => {
  vi.spyOn(api, 'get').mockResolvedValue({
    data: { success: true, data: {} },
  })
})

describe('automatic switching quick option', () => {
  test.each([2, 5])(
    'saves task retry limits for Midjourney channel type %s',
    async (channelType) => {
      const user = userEvent.setup()
      const saved: ChannelFormValues[] = []
      render(
        <QuickOptionsHarness
          channelType={channelType}
          layout={channelType === 2 ? 'stacked' : 'inline'}
          confirm={() => Promise.resolve(true)}
          onSave={(values) => saved.push(values)}
        />
      )
      await user.click(
        screen.getByRole('switch', { name: 'Automatic switching' })
      )
      const minutes = screen.getByRole('spinbutton', {
        name: 'Retry window (minutes)',
      })
      const attempts = screen.getByRole('spinbutton', {
        name: 'Total attempts',
      })
      await user.clear(minutes)
      await user.type(minutes, '2')
      await user.clear(attempts)
      await user.type(attempts, '4')
      await user.click(screen.getByRole('button', { name: 'Save' }))
      await waitFor(() => expect(saved).toHaveLength(1))
      expect(saved[0]).toMatchObject({
        auto_switch_enabled: true,
        auto_switch_retry_window_minutes: 2,
        auto_switch_max_attempts: 4,
      })
    }
  )

  test.each(['stacked', 'inline'] as const)(
    '%s layout saves an opt-in independently of auto-disable and resets it to off',
    async (layout) => {
      const user = userEvent.setup()
      const saved: ChannelFormValues[] = []
      render(
        <QuickOptionsHarness
          layout={layout}
          channelType={CHANNEL_TYPE_TASK_PLUGIN}
          values={{ auto_ban: 0 }}
          confirm={() => Promise.resolve(true)}
          onSave={(values) => saved.push(values)}
        />
      )
      const toggle = screen.getByRole('switch', { name: 'Automatic switching' })
      expect(toggle).not.toBeChecked()
      toggle.focus()
      await user.keyboard(' ')
      expect(toggle).toBeChecked()
      await user.click(screen.getByRole('button', { name: 'Save' }))
      await waitFor(() => expect(saved).toHaveLength(1))
      expect(saved[0]).toMatchObject({ auto_switch_enabled: true, auto_ban: 0 })
      await user.click(screen.getByRole('button', { name: 'Reset' }))
      expect(toggle).not.toBeChecked()
    }
  )

  test('a disabled form preserves the persisted automatic switching setting', async () => {
    const user = userEvent.setup()
    render(
      <QuickOptionsHarness
        disabled
        values={{ auto_switch_enabled: true }}
        confirm={() => Promise.resolve(true)}
      />
    )
    const toggle = screen.getByRole('switch', { name: 'Automatic switching' })
    expect(toggle).toBeChecked()
    expect(toggle).toHaveAttribute('aria-disabled', 'true')
    await user.click(toggle)
    expect(toggle).toBeChecked()
  })
})

describe('header passthrough quick option', () => {
  test('is checked when the header override contains the wildcard rule', () => {
    render(
      <QuickOptionsHarness
        values={{ header_override: '{"*": true, "X-Foo": "bar"}' }}
        confirm={() => Promise.resolve(true)}
      />
    )
    expect(screen.getByRole('switch', HEADERS_SWITCH)).toBeChecked()
  })

  test('is unchecked when the header override has no wildcard rule', () => {
    render(
      <QuickOptionsHarness
        values={{ header_override: '{"X-Foo": "bar"}' }}
        confirm={() => Promise.resolve(true)}
      />
    )
    expect(screen.getByRole('switch', HEADERS_SWITCH)).not.toBeChecked()
  })

  test('enabling asks for confirmation and merges the wildcard rule into existing overrides on approval', async () => {
    const user = userEvent.setup()
    const confirm = vi.fn(() => Promise.resolve(true))
    const saved: ChannelFormValues[] = []
    render(
      <QuickOptionsHarness
        values={{ header_override: '{"X-Foo": "bar"}' }}
        confirm={confirm}
        onSave={(values) => saved.push(values)}
      />
    )
    const toggle = screen.getByRole('switch', HEADERS_SWITCH)
    await user.click(toggle)
    expect(confirm).toHaveBeenCalledWith('headers')
    await waitFor(() => expect(toggle).toBeChecked())
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saved).toHaveLength(1))
    expect(JSON.parse(saved[0].header_override ?? '')).toEqual({
      '*': true,
      'X-Foo': 'bar',
    })
  })

  test('declining the confirmation leaves the header override untouched', async () => {
    const user = userEvent.setup()
    const saved: ChannelFormValues[] = []
    render(
      <QuickOptionsHarness
        values={{ header_override: '' }}
        confirm={() => Promise.resolve(false)}
        onSave={(values) => saved.push(values)}
      />
    )
    const toggle = screen.getByRole('switch', HEADERS_SWITCH)
    await user.click(toggle)
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saved).toHaveLength(1))
    expect(toggle).not.toBeChecked()
    expect(saved[0].header_override).toBe('')
  })

  test('disabling removes the wildcard rule immediately without asking', async () => {
    const user = userEvent.setup()
    const confirm = vi.fn(() => Promise.resolve(true))
    const saved: ChannelFormValues[] = []
    render(
      <QuickOptionsHarness
        values={{ header_override: '{"*": true}' }}
        confirm={confirm}
        onSave={(values) => saved.push(values)}
      />
    )
    const toggle = screen.getByRole('switch', HEADERS_SWITCH)
    expect(toggle).toBeChecked()
    await user.click(toggle)
    expect(confirm).not.toHaveBeenCalled()
    expect(toggle).not.toBeChecked()
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saved).toHaveLength(1))
    expect(saved[0].header_override).toBe('')
  })

  test('invalid header override JSON disables the switch and explains why', async () => {
    const user = userEvent.setup()
    const confirm = vi.fn(() => Promise.resolve(true))
    render(
      <QuickOptionsHarness
        values={{ header_override: '{"*": tru' }}
        confirm={confirm}
      />
    )
    const toggle = screen.getByRole('switch', HEADERS_SWITCH)
    expect(toggle).toHaveAttribute('aria-disabled', 'true')
    expect(toggle).not.toBeChecked()
    expect(
      screen.getByText('Fix the Request Header Override JSON first')
    ).toBeVisible()
    await user.click(toggle)
    expect(confirm).not.toHaveBeenCalled()
  })

  test('inline layout surfaces the warning as the toggle tooltip', () => {
    render(
      <QuickOptionsHarness
        layout='inline'
        confirm={() => Promise.resolve(true)}
      />
    )
    const toggle = screen.getByRole('switch', HEADERS_SWITCH)
    expect(toggle.closest('[title]')).toHaveAttribute(
      'title',
      'Enable when the upstream needs client information from Codex or Claude Code headers; may expose client information'
    )
  })
})

describe('body passthrough quick option', () => {
  test.each([
    { channelType: 1, enabled: true },
    { channelType: CHANNEL_TYPE_ADVANCED_CUSTOM, enabled: true },
    { channelType: CHANNEL_TYPE_ADVANCED_CUSTOM, enabled: false },
    { channelType: CHANNEL_TYPE_ADVANCED_CUSTOM, enabled: undefined },
  ])(
    'channel type $channelType preserves body passthrough $enabled through create, update and reload',
    ({ channelType, enabled }) => {
      const channel = channelSchema.parse({
        id: 42,
        name: 'Body passthrough channel',
        type: channelType,
        key: '',
        status: 1,
        created_time: 0,
        test_time: 0,
        response_time: 0,
        balance_updated_time: 0,
        setting: JSON.stringify({ pass_through_body_enabled: enabled }),
      })
      const values = transformChannelToFormDefaults(channel)
      const payloads = [
        transformFormDataToCreatePayload(values).channel,
        transformFormDataToUpdatePayload(values, channel.id),
      ]
      for (const payload of payloads) {
        expect(
          JSON.parse(payload.setting ?? '{}').pass_through_body_enabled
        ).toBe(enabled === true)
        expect(
          transformChannelToFormDefaults({ ...channel, ...payload })
            .pass_through_body_enabled
        ).toBe(enabled === true)
      }
    }
  )

  test('enabling asks for confirmation and disabling does not', async () => {
    const user = userEvent.setup()
    const confirm = vi.fn(() => Promise.resolve(true))
    render(<QuickOptionsHarness confirm={confirm} />)
    const toggle = screen.getByRole('switch', BODY_SWITCH)
    expect(toggle).not.toBeChecked()
    await user.click(toggle)
    expect(confirm).toHaveBeenCalledWith('body')
    await waitFor(() => expect(toggle).toBeChecked())
    await user.click(toggle)
    expect(toggle).not.toBeChecked()
    expect(confirm).toHaveBeenCalledTimes(1)
  })

  test('declining the confirmation keeps body passthrough off', async () => {
    const user = userEvent.setup()
    const saved: ChannelFormValues[] = []
    render(
      <QuickOptionsHarness
        confirm={() => Promise.resolve(false)}
        onSave={(values) => saved.push(values)}
      />
    )
    const toggle = screen.getByRole('switch', BODY_SWITCH)
    await user.click(toggle)
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => expect(saved).toHaveLength(1))
    expect(toggle).not.toBeChecked()
    expect(saved[0].pass_through_body_enabled).toBe(false)
  })

  test('shows the consequence warning as the switch description', () => {
    render(<QuickOptionsHarness confirm={() => Promise.resolve(true)} />)
    expect(
      screen.getByText(
        'Preserve upstream-specific fields when API formats match; bypasses model redirect, parameter override and format conversion'
      )
    ).toBeVisible()
  })
})

test('task plugin channels hide both passthrough switches', () => {
  render(
    <QuickOptionsHarness
      channelType={CHANNEL_TYPE_TASK_PLUGIN}
      confirm={() => Promise.resolve(true)}
    />
  )
  expect(screen.queryByRole('switch', BODY_SWITCH)).not.toBeInTheDocument()
  expect(screen.queryByRole('switch', HEADERS_SWITCH)).not.toBeInTheDocument()
  expect(
    screen.getByRole('switch', { name: 'Auto-disable channel' })
  ).toBeInTheDocument()
})

describe('responses websocket quick option', () => {
  const WEBSOCKET_SWITCH = { name: 'Responses WebSocket' }

  test.each([
    1,
    57,
    CHANNEL_TYPE_ADVANCED_CUSTOM,
    CHANNEL_TYPE_SUB2API,
    CHANNEL_TYPE_NEW_API,
  ])('is offered for channel type %s', (channelType) => {
    render(
      <QuickOptionsHarness
        channelType={channelType}
        confirm={() => Promise.resolve(true)}
      />
    )
    expect(screen.getByRole('switch', WEBSOCKET_SWITCH)).toBeInTheDocument()
  })

  test.each([14, CHANNEL_TYPE_TASK_PLUGIN])(
    'is hidden for channel type %s',
    (channelType) => {
      render(
        <QuickOptionsHarness
          channelType={channelType}
          confirm={() => Promise.resolve(true)}
        />
      )
      expect(
        screen.queryByRole('switch', WEBSOCKET_SWITCH)
      ).not.toBeInTheDocument()
    }
  )
})

describe('automatic switching retry limits', () => {
  test.each(['inline', 'stacked'] as const)(
    '%s edits and preserves retry limits while toggling',
    async (layout) => {
      const saved: ChannelFormValues[] = []
      const user = userEvent.setup()
      render(
        <QuickOptionsHarness
          layout={layout}
          confirm={() => Promise.resolve(true)}
          onSave={(value) => saved.push(value)}
        />
      )
      expect(
        screen.queryByRole('spinbutton', { name: 'Total attempts' })
      ).not.toBeInTheDocument()
      const toggle = screen.getByRole('switch', { name: 'Automatic switching' })
      await user.click(toggle)
      const minutes = screen.getByRole('spinbutton', {
        name: 'Retry window (minutes)',
      })
      const attempts = screen.getByRole('spinbutton', {
        name: 'Total attempts',
      })
      expect(minutes).toHaveValue(10)
      expect(attempts).toHaveValue(3)
      await user.clear(minutes)
      await user.type(minutes, '120')
      await user.clear(attempts)
      await user.type(attempts, '10')
      await user.click(toggle)
      await user.click(toggle)
      expect(
        screen.getByRole('spinbutton', { name: 'Total attempts' })
      ).toHaveValue(10)
      await user.click(screen.getByRole('button', { name: 'Save' }))
      await waitFor(() => expect(saved).toHaveLength(1))
      expect(saved[0]).toMatchObject({
        auto_switch_retry_window_minutes: 120,
        auto_switch_max_attempts: 10,
      })
      const payload = transformFormDataToCreatePayload(saved[0])
      expect(JSON.parse(payload.channel.settings ?? '{}')).toMatchObject({
        auto_switch_retry_window_minutes: 120,
        auto_switch_max_attempts: 10,
      })
    }
  )
  test.each([0, -1, 1.5, 11, Number.NaN])(
    'rejects invalid attempt value %s',
    (attempts) => {
      const result = channelFormSchema.safeParse({
        ...CHANNEL_FORM_DEFAULT_VALUES,
        name: 'test',
        models: 'image',
        auto_switch_max_attempts: attempts,
      })
      expect(result.success).toBe(false)
      if (!result.success) {
        expect(
          result.error.issues.some((issue) =>
            issue.path.includes('auto_switch_max_attempts')
          )
        ).toBe(true)
      }
    }
  )
  test.each([0, -1, 1.5, 121, Number.NaN])(
    'rejects invalid minute value %s',
    (minutes) => {
      const result = channelFormSchema.safeParse({
        ...CHANNEL_FORM_DEFAULT_VALUES,
        name: 'test',
        models: 'image',
        auto_switch_retry_window_minutes: minutes,
      })
      expect(result.success).toBe(false)
      if (!result.success) {
        expect(
          result.error.issues.some((issue) =>
            issue.path.includes('auto_switch_retry_window_minutes')
          )
        ).toBe(true)
      }
    }
  )
})

test('bulk automatic switching displays stored limits, saves one uniform update and preserves limits on disable', async () => {
  const user = userEvent.setup()
  const rows = [297, 296].map((id, index) =>
    channelSchema.parse({
      id,
      name: `video-${id}`,
      type: 1,
      key: '',
      status: 1,
      created_time: 0,
      test_time: 0,
      response_time: 0,
      balance_updated_time: 0,
      settings: JSON.stringify({
        auto_switch_enabled: index === 0,
        auto_switch_retry_window_minutes: 20,
        auto_switch_max_attempts: index === 0 ? 5 : 8,
      }),
    })
  )
  const post = vi.spyOn(api, 'post').mockImplementation(async (_url, data) => {
    const { ids, ...settings } = data as {
      ids: number[]
      auto_switch_enabled: boolean
    }
    for (const row of rows.filter((ch) => ids.includes(ch.id))) {
      row.settings = JSON.stringify({
        ...JSON.parse(row.settings),
        ...settings,
      })
    }
    return { data: { success: true, data: 2 } }
  })
  const client = new QueryClient({
    defaultOptions: { mutations: { retry: false } },
  })
  const saved = vi.fn()
  const open = () =>
    render(
      <QueryClientProvider client={client}>
        <BatchAutoSwitchDialog
          channels={rows}
          onClose={() => {}}
          onSaved={saved}
        />
      </QueryClientProvider>
    )
  let dialog = open()
  const minutes = () =>
    screen.getByRole('spinbutton', { name: 'Retry window (minutes)' })
  const attempts = () =>
    screen.getByRole('spinbutton', { name: 'Total attempts' })
  const apply = () =>
    user.click(
      screen.getByRole('button', { name: /Apply to selected channels/ })
    )
  expect(minutes()).toHaveValue(10)
  expect(attempts()).toHaveValue(3)
  await user.clear(minutes())
  await user.type(minutes(), '121')
  await apply()
  expect(post).not.toHaveBeenCalled()
  expect(await screen.findByRole('alert')).toHaveTextContent('Retry window')
  await user.clear(minutes())
  await user.type(minutes(), '30')
  await user.clear(attempts())
  await user.type(attempts(), '5')
  await apply()
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1))
  expect(post).toHaveBeenCalledWith(
    '/api/channel/batch/auto-switch',
    {
      ids: [297, 296],
      auto_switch_enabled: true,
      auto_switch_retry_window_minutes: 30,
      auto_switch_max_attempts: 5,
    },
    expect.anything()
  )
  dialog.unmount()
  dialog = open()
  expect(minutes()).toHaveValue(30)
  expect(attempts()).toHaveValue(5)
  await user.click(screen.getByRole('switch'))
  expect(screen.queryByRole('spinbutton')).toBeNull()
  await apply()
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(2))
  expect(post).toHaveBeenLastCalledWith(
    '/api/channel/batch/auto-switch',
    { ids: [297, 296], auto_switch_enabled: false },
    expect.anything()
  )
  dialog.unmount()
  open()
  expect(screen.getByRole('switch')).not.toBeChecked()
  await user.click(screen.getByRole('switch'))
  expect(minutes()).toHaveValue(30)
  expect(attempts()).toHaveValue(5)
})
