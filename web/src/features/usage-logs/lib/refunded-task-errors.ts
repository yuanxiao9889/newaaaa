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
import { LOG_TYPE_ENUM } from '../constants'
import type { UsageLog } from '../data/schema'
import { parseLogOther } from './format'

/** Pair only an unambiguous terminal error and its confirmed full refund. */
export function groupRefundedTaskErrors(logs: UsageLog[]): UsageLog[] {
  const tasks = new Map<
    string,
    { error?: UsageLog; refund?: UsageLog; ambiguous?: boolean }
  >()
  for (const log of logs) {
    const isError = log.type === LOG_TYPE_ENUM.ERROR
    if (
      !isError &&
      log.type !== LOG_TYPE_ENUM.REFUND &&
      log.type !== LOG_TYPE_ENUM.PRE_CONSUME_ROLLBACK
    ) {
      continue
    }
    const other = parseLogOther(log.other)
    if (typeof other?.task_id !== 'string' || !other.task_id) continue
    if (isError) {
      // The async worker assigns the task ID as the final error's request ID.
      if (log.quota !== 0 || log.request_id !== other.task_id) continue
    } else if (
      other.billing_state !== 'refunded' ||
      other.actual_quota !== 0 ||
      log.quota <= 0 ||
      other.pre_consumed_quota !== log.quota
    ) {
      continue
    }

    const key = `${log.user_id}:${other.task_id}`
    const pair = tasks.get(key) ?? {}
    const side = isError ? 'error' : 'refund'
    if (pair[side]) pair.ambiguous = true
    pair[side] = log
    tasks.set(key, pair)
  }

  const refundByError = new Map<UsageLog, UsageLog>()
  const pairedRefunds = new Set<UsageLog>()
  for (const { error, refund, ambiguous } of tasks.values()) {
    if (!error || !refund || ambiguous) continue
    refundByError.set(error, refund)
    pairedRefunds.add(refund)
  }
  if (pairedRefunds.size === 0) return logs

  // Keep the error's original position and timestamp in the sorted list.
  return logs
    .filter((log) => !pairedRefunds.has(log))
    .map((log) => {
      const taskRefund = refundByError.get(log)
      return taskRefund ? { ...log, taskRefund } : log
    })
}
