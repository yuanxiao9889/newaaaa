import { zodResolver } from '@hookform/resolvers/zod'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState, type JSX } from 'react'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { ErrorState } from '@/components/error-state'
import { LoadingState } from '@/components/loading-state'
import { Button } from '@/components/ui/button'
import {
  Form,
  FormField,
  FormItem,
  FormLabel,
  FormControl,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'

import { SettingsForm } from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import {
  fetchRegistrationRisk,
  registrationRiskKey,
  registrationRules,
  saveRegistrationRules,
  type RegistrationRisk,
  type RegistrationRules,
  type RuleChange,
} from './lib/registration-risk'
import { RegistrationAlerts } from './registration-alerts'

export function RegistrationRiskSection(): JSX.Element {
  const { t } = useTranslation()
  const query = useQuery({
    queryKey: registrationRiskKey,
    queryFn: fetchRegistrationRisk,
    refetchInterval: 60000,
  })
  if (!query.data) {
    if (query.isError) {
      return (
        <ErrorState
          title={t('Failed to load settings')}
          onRetry={() => void query.refetch()}
        />
      )
    }
    return <LoadingState />
  }
  return (
    <SettingsSection title={t('Registration risk')} className='min-w-0 pb-6'>
      <div className='flex flex-wrap items-center justify-between gap-2'>
        <p className='text-muted-foreground max-w-2xl text-sm'>
          {t(
            'Alerts only. Web and canvas signups are counted together. No accounts are blocked.'
          )}
        </p>
        <Button
          variant='outline'
          size='sm'
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          {t('Refresh')}
        </Button>
      </div>
      {query.isError && (
        <p role='alert' className='text-destructive text-sm'>
          {t('Refresh failed. Showing previous data.')}
        </p>
      )}
      <RiskForm rules={query.data.rules} />
      <RegistrationAlerts data={query.data} />
    </SettingsSection>
  )
}

function RiskForm(props: { rules: RegistrationRules }): JSX.Element {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [pending, setPending] = useState<RuleChange | null>(null)
  const form = useForm<RegistrationRules>({
    defaultValues: props.rules,
    resolver: zodResolver(registrationRules, {
      error: (issue) => {
        const cooldown = issue.path?.[0] === 'cooldown_minutes'
        return t('Enter a whole number from {{min}} to {{max}}', {
          min: cooldown ? 1 : 2,
          max: cooldown ? 60 : 256,
        })
      },
    }),
  })
  const { isDirty, defaultValues } = form.formState
  const mutation = useMutation({
    mutationFn: saveRegistrationRules,
    onSuccess: (rules) => {
      form.reset(rules)
      client.setQueryData<RegistrationRisk>(
        registrationRiskKey,
        (old) => old && { ...old, rules }
      )
      void client.invalidateQueries({
        queryKey: ['system-options'],
        exact: true,
      })
      toast.success(t('Settings updated successfully'))
    },
    onSettled: () => {
      setPending(null)
      void client.invalidateQueries({ queryKey: registrationRiskKey })
    },
  })
  useEffect(() => {
    if (!isDirty) form.reset(props.rules)
  }, [form, props.rules, isDirty])
  const labels: Record<keyof RegistrationRules, string> = {
    same_source: t('Same source in 10 minutes'),
    multiple_sources: t('Multiple sources in 10 minutes'),
    hourly_volume: t('All signups in 1 hour'),
    cooldown_minutes: t('Minutes between alerts per rule'),
  }
  const fields = Object.keys(labels) as (keyof RegistrationRules)[]
  const changed = fields.some(
    (name) => defaultValues?.[name] !== props.rules[name]
  )
  const submit = form.handleSubmit((rules) => {
    if (!changed) setPending({ rules, previous: props.rules })
  })
  return (
    <Form {...form}>
      <SettingsForm
        onSubmit={submit}
        noValidate
        className='rounded-xl border p-4 lg:grid-cols-2 xl:grid-cols-4'
      >
        <SettingsPageFormActions
          onSave={submit}
          onReset={() => form.reset(props.rules)}
          isResetDisabled={!isDirty || mutation.isPending}
          isSaving={mutation.isPending}
          isSaveDisabled={!isDirty || changed}
        />
        {fields.map((name) => {
          const cooldown = name === 'cooldown_minutes'
          const min = cooldown ? 1 : 2,
            max = cooldown ? 60 : 256
          return (
            <FormField
              key={name}
              control={form.control}
              name={name}
              render={({ field, fieldState }) => (
                <FormItem>
                  <FormLabel>{labels[name]}</FormLabel>
                  <FormControl>
                    <Input
                      {...field}
                      type='number'
                      min={min}
                      max={max}
                      step={1}
                      disabled={mutation.isPending}
                      value={Number.isFinite(field.value) ? field.value : ''}
                      onChange={(event) =>
                        field.onChange(event.target.valueAsNumber)
                      }
                    />
                  </FormControl>
                  {fieldState.error && <FormMessage />}
                </FormItem>
              )}
            />
          )
        })}
      </SettingsForm>
      {changed && isDirty && (
        <p role='alert' className='text-destructive text-sm'>
          {t('Registration rules changed. Reload before saving.')}
        </p>
      )}
      {mutation.isError && (
        <p role='alert' className='text-destructive text-sm'>
          {t('Failed to update settings')}
        </p>
      )}
      <ConfirmDialog
        open={!!pending}
        onOpenChange={(open) => {
          if (!open && !mutation.isPending) setPending(null)
        }}
        title={t('Confirm changes')}
        confirmText={t('Save Changes')}
        isLoading={mutation.isPending}
        desc={
          <span className='grid gap-2'>
            {pending &&
              fields
                .filter((key) => pending.rules[key] !== pending.previous[key])
                .map((key) => (
                  <span key={key}>
                    {labels[key]} · {pending.previous[key]} →{' '}
                    {pending.rules[key]}
                  </span>
                ))}
          </span>
        }
        handleConfirm={() => {
          if (pending && !mutation.isPending) mutation.mutate(pending)
        }}
      />
    </Form>
  )
}
