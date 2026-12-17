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
import type { ReactElement } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import {
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { toIntlLocale } from '@/i18n/languages'
import { formatNumber } from '@/lib/format'

import { SettingsCard } from '../components/settings-card'
import { SettingsSwitchField } from '../components/settings-form-layout'
import { safeNumberFieldProps } from '../utils/numeric-field'
import type { TextStreamStats } from './api'
import type { RoutingPolicyFormValues } from './routing-form'

export function TextStreamSection(props: {
  stats?: TextStreamStats
}): ReactElement {
  const { t } = useTranslation()
  const { control, getValues, resetField } =
    useFormContext<RoutingPolicyFormValues>()
  const ping = useWatch({ control, name: 'TextStreamPingEnabled' })
  // An invalid draft would otherwise block saving while the input is disabled.
  function restoreInvalidIntervals(): void {
    for (const name of [
      'TextStreamPingSeconds',
      'TextStreamIdleSeconds',
    ] as const) {
      const value = getValues(name)
      if (!Number.isInteger(value) || value < 1 || value > 3600) {
        resetField(name)
      }
    }
  }
  const fields = [
    {
      name: 'TextStreamPingSeconds',
      label: t('First heartbeat (seconds)'),
      description: t(
        'For Responses, heartbeats always wait for upstream headers.'
      ),
      disabled: !ping,
    },
    {
      name: 'TextStreamIdleSeconds',
      label: t('Idle interval (seconds)'),
      description: t(
        'While streaming, each data event restarts the idle timer.'
      ),
      disabled: !ping,
    },
    {
      name: 'TextStreamRetrySeconds',
      label: t('Retry window (seconds)'),
      description: t(
        'This limits when a retry can start. It does not stop an active request.'
      ),
      disabled: false,
    },
    {
      name: 'TextStreamMaxRetries',
      label: t('Maximum extra attempts'),
      description: t(
        'Set to 0 to disable retries. Stricter global limits still apply.'
      ),
      disabled: false,
    },
  ] as const
  return (
    <SettingsCard
      title={t('Text streaming')}
      description={t(
        'Image and video generation keep their existing settings.'
      )}
      className='shadow-none'
    >
      <div className='space-y-4'>
        <FormField
          control={control}
          name='TextStreamPingEnabled'
          render={({ field }) => (
            <SettingsSwitchField
              controlId='text-stream-ping'
              checked={field.value}
              onCheckedChange={(enabled) => {
                if (!enabled) restoreInvalidIntervals()
                field.onChange(enabled)
              }}
              label={t('Send heartbeats')}
            />
          )}
        />
        <div className='grid gap-4 sm:grid-cols-2'>
          {fields.map((item) => {
            const retries = item.name === 'TextStreamMaxRetries'
            return (
              <FormField
                key={item.name}
                control={control}
                name={item.name}
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{item.label}</FormLabel>
                    <FormControl>
                      <Input
                        type='number'
                        min={retries ? 0 : 1}
                        max={retries ? 99 : 3600}
                        step={1}
                        disabled={item.disabled}
                        {...safeNumberFieldProps(field)}
                      />
                    </FormControl>
                    <FormDescription>{item.description}</FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            )
          })}
        </div>
        {props.stats && props.stats.total > 0 ? (
          <TextStreamSummary stats={props.stats} />
        ) : null}
      </div>
    </SettingsCard>
  )
}

function TextStreamSummary({
  stats,
}: {
  stats: TextStreamStats
}): ReactElement {
  const { t, i18n } = useTranslation()
  const locale = toIntlLocale(i18n.resolvedLanguage || i18n.language)
  const percent = new Intl.NumberFormat(locale, {
    style: 'percent',
    maximumFractionDigits: 2,
  })
  const title = t('Text streams on this instance in the last hour')
  const metrics = [
    { label: t('Total'), value: stats.total },
    { label: t('Completed'), value: stats.completed },
    {
      label: t('Canceled before first data'),
      value: stats.canceled_before_data,
    },
    {
      label: t('Disconnected after first data'),
      value: stats.disconnected_after_data,
    },
    { label: t('Failed'), value: stats.failed },
    {
      label: t('Overall disconnect rate'),
      value: percent.format(
        (stats.canceled_before_data + stats.disconnected_after_data) /
          stats.total
      ),
    },
    { label: t('Retried'), value: stats.retried },
    { label: t('Succeeded after retry'), value: stats.recovered },
  ]
  if (stats.retried > 0) {
    metrics.push({
      label: t('Retry success rate'),
      value: percent.format(stats.recovered / stats.retried),
    })
  }
  if (stats.first_data_samples > 0) {
    metrics.push({
      label: t('Average time to first data (ms)'),
      value: stats.avg_first_data_ms,
    })
  }
  return (
    <section aria-label={title} className='space-y-3 border-t pt-4'>
      <h3 className='text-sm font-medium'>{title}</h3>
      <dl className='grid grid-cols-2 gap-4 lg:grid-cols-5'>
        {metrics.map(({ label, value }) => (
          <div key={label} className='flex flex-col justify-between gap-1'>
            <dt className='text-muted-foreground text-xs'>{label}</dt>
            <dd className='font-medium tabular-nums'>
              {typeof value === 'string' ? value : formatNumber(value, locale)}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
