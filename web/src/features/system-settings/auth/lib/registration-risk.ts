import { z } from 'zod'

import { api } from '@/lib/http-client'
import { requireServerSuccess } from '@/lib/server-error-message'

const threshold = z.number().int().min(2).max(256)
export const registrationRules = z.object({
  same_source: threshold,
  multiple_sources: threshold,
  hourly_volume: threshold,
  cooldown_minutes: z.number().int().min(1).max(60),
})
export type RegistrationRules = z.infer<typeof registrationRules>
const registrationRisk = z.object({
  rules: registrationRules,
  alerts: z.array(
    z.object({
      timestamp: z.number(),
      user_id: z.number(),
      threshold: z.number(),
      rule: z.enum(['same_source', 'multiple_sources', 'hourly_volume']),
      recent: z.number(),
      hour: z.number(),
      sources: z.number(),
      same_source: z.number(),
      same_domain: z.number(),
      capped: z.boolean(),
    })
  ),
})
export type RegistrationRisk = z.infer<typeof registrationRisk>
export type RuleChange = {
  rules: RegistrationRules
  previous: RegistrationRules
}
const endpoint = '/api/option/registration-risk'
type ResponseBody = { success: boolean; data: unknown; message?: string }
export const registrationRiskKey = [
  'system-options',
  'registration-risk',
] as const

export async function fetchRegistrationRisk(): Promise<RegistrationRisk> {
  const result = await api.get<ResponseBody>(endpoint)
  return registrationRisk.parse(requireServerSuccess(result.data).data)
}
export async function saveRegistrationRules(
  change: RuleChange
): Promise<RegistrationRules> {
  const result = await api.put<ResponseBody>(endpoint, change)
  return registrationRules.parse(requireServerSuccess(result.data).data)
}
