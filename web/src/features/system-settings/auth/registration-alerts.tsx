import type { JSX } from 'react'
import { useTranslation } from 'react-i18next'

import {
  StaticDataTable,
  type StaticDataTableColumn,
} from '@/components/data-table'
import { EmptyState } from '@/components/empty-state'
import { Badge } from '@/components/ui/badge'
import { useIsMobile } from '@/hooks/use-mobile'
import { formatTimestampToDate } from '@/lib/format'

import type { RegistrationRisk } from './lib/registration-risk'

type Entry = RegistrationRisk['alerts'][number]
export function RegistrationAlerts(props: {
  data: RegistrationRisk
}): JSX.Element {
  const { t } = useTranslation()
  const mobile = useIsMobile()
  const names = {
    same_source: t('Same source in 10 minutes'),
    multiple_sources: t('Multiple sources in 10 minutes'),
    hourly_volume: t('All signups in 1 hour'),
  }
  const columns: StaticDataTableColumn<Entry>[] = [
    {
      id: 'time',
      header: t('Time'),
      cell: (row) => formatTimestampToDate(row.timestamp, 'milliseconds'),
    },
    { id: 'rule', header: t('Alert rule'), cell: (row) => names[row.rule] },
    {
      id: 'count',
      header: t('Count / threshold'),
      cell: (row) => {
        const total = {
          same_source: row.same_source,
          multiple_sources: row.recent,
          hourly_volume: row.hour,
        }
        return (
          <span className='font-medium tabular-nums'>
            {total[row.rule]}
            {row.capped ? '+' : ''} / {row.threshold}
          </span>
        )
      },
    },
    { id: 'user', header: t('User ID'), cell: (row) => row.user_id },
    {
      id: 'sources',
      header: t('Sources in 10 minutes'),
      cell: (row) => row.sources,
    },
    {
      id: 'domain',
      header: t('Same email domain in 10 minutes'),
      cell: (row) => row.same_domain,
    },
  ]
  const mobileDetails: StaticDataTableColumn<Entry> = {
    id: 'details',
    header: t('Event'),
    cell: (row, index) => (
      <dl className='grid grid-cols-2 gap-2 py-1 whitespace-normal'>
        {columns.map((column) => (
          <div key={column.id}>
            <dt className='text-muted-foreground text-xs'>{column.header}</dt>
            <dd>{column.cell?.(row, index)}</dd>
          </div>
        ))}
      </dl>
    ),
  }
  return (
    <section className='flex min-w-0 flex-col gap-3'>
      <div className='flex flex-wrap items-center gap-2'>
        <h3 className='font-semibold'>{t('Recent registration alerts')}</h3>
        <Badge variant='secondary'>{props.data.alerts.length}</Badge>
      </div>
      <p className='text-muted-foreground text-sm'>
        {t('Up to 100 alerts from the last 7 days. Refreshes every minute.')}
      </p>
      <StaticDataTable
        data={props.data.alerts}
        columns={mobile ? [mobileDetails] : columns}
        getRowKey={(row) => [row.timestamp, row.user_id, row.rule].join('-')}
        className='max-w-full overflow-x-auto rounded-lg border'
        emptyContent={
          <EmptyState
            className='min-h-32'
            title={t('No registration alerts')}
            description={t('New alerts will appear here.')}
          />
        }
      />
    </section>
  )
}
