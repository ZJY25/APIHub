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
import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'

import { formatQuota } from '@/lib/format'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { ProfileHeader } from '../components/profile-header'
import type { UserProfile } from '../types'

const profile: UserProfile = {
  id: '1',
  username: 'alice',
  display_name: 'Alice',
  role: 1,
  quota: 250000,
  used_quota: 0,
  request_count: 0,
  status: 1,
  aff_count: 0,
  aff_quota: 0,
  aff_history_quota: 0,
  created_time: 0,
}

beforeEach(() => {
  useSystemConfigStore.getState().setConfig({
    currency: {
      ...DEFAULT_CURRENCY_CONFIG,
      quotaDisplayType: 'USD',
      usdExchangeRate: 1,
    },
  })
})

describe('profile header balance stat', () => {
  it('inheriting member shows the department balance label instead of a zero balance', () => {
    render(
      <ProfileHeader
        profile={{ ...profile, quota: 0, allocation_mode: 'inherit' }}
        loading={false}
      />
    )

    expect(screen.getByText('Inherits department balance')).toBeInTheDocument()
    expect(screen.getByText('Current Balance')).toBeInTheDocument()
  })

  it('fixed member keeps showing the wallet balance', () => {
    render(
      <ProfileHeader
        profile={{ ...profile, allocation_mode: 'fixed' }}
        loading={false}
      />
    )

    expect(
      screen.queryByText('Inherits department balance')
    ).not.toBeInTheDocument()
    expect(screen.getByText(formatQuota(profile.quota))).toBeInTheDocument()
  })
})
