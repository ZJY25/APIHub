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
import { afterEach, beforeEach, describe, expect, test } from 'vitest'

import {
  formatLogQuota,
  formatQuota,
  getEditableQuotaStep,
  parseQuotaFromDollars,
  quotaUnitsToEditableAmount,
} from '@/lib/format'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

const cnyConfig = {
  ...DEFAULT_CURRENCY_CONFIG,
  quotaDisplayType: 'CNY' as const,
  quotaPerUnit: 500000,
  usdExchangeRate: 7.3,
}

beforeEach(() => {
  useSystemConfigStore.getState().setConfig({ currency: cnyConfig })
})

afterEach(() => {
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
})

describe('quota currency precision', () => {
  test('formats quota balances with two decimals', () => {
    expect(formatQuota(845890)).toContain('12.35')
  })

  test('clamps user-entered currency amounts to cents before conversion', () => {
    expect(parseQuotaFromDollars(12.345)).toBe(845890)
    expect(parseQuotaFromDollars(12.344)).toBe(845205)
  })

  test('returns a one-cent input step and two-decimal editable amount', () => {
    expect(getEditableQuotaStep()).toBe(0.01)
    expect(quotaUnitsToEditableAmount(845890)).toBe(12.35)
  })

  test('formats log amounts with the same two decimals as balance displays', () => {
    useSystemConfigStore.getState().setConfig({
      currency: { ...cnyConfig, quotaDisplayType: 'USD', usdExchangeRate: 1 },
    })

    expect(formatLogQuota(845890)).toContain('1.69')
    expect(formatLogQuota(845890)).not.toContain('1.6918')
  })

  test('does not expose currency round-trip tails in log amounts', () => {
    expect(formatLogQuota(205479)).not.toContain('2.9999')
    expect(formatLogQuota(205479)).toContain('3')
  })
})
