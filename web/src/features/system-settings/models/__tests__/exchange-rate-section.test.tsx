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
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { api } from '@/lib/api'

import { SettingsPageProvider } from '../../components/settings-page-context'
import { ExchangeRateSection } from '../exchange-rate-section'

const defaults = {
  USDExchangeRate: 7.3,
  'exchange_rate_setting.auto_sync_enabled': true,
  'exchange_rate_setting.last_sync_at': 0,
}

function renderSection(
  defaultValues: typeof defaults = defaults
): ReturnType<typeof render> {
  const actions = document.createElement('div')
  document.body.appendChild(actions)
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <SettingsPageProvider actionsContainer={actions}>
        <ExchangeRateSection defaultValues={defaultValues} />
      </SettingsPageProvider>
    </QueryClientProvider>
  )
}

afterEach(() => {
  cleanup()
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})

describe('exchange rate section', () => {
  it('shows the stored rate and the last successful sync time', () => {
    renderSection({
      ...defaults,
      'exchange_rate_setting.last_sync_at': 1_780_000_000,
    })

    expect(
      screen.getByRole('spinbutton', { name: 'USD Exchange Rate' })
    ).toHaveValue(7.3)
    expect(screen.getByText(/^Last updated:/)).toBeInTheDocument()
  })

  it('refreshes the rate from the server and updates the input', async () => {
    const post = vi.spyOn(api, 'post').mockResolvedValue({
      data: {
        success: true,
        message: '',
        data: { usd_exchange_rate: 7.15 },
      },
    })
    renderSection()
    const user = userEvent.setup()

    await user.click(screen.getByRole('button', { name: 'Refresh' }))

    expect(post).toHaveBeenCalledWith('/api/option/exchange_rate/sync')
    await waitFor(() =>
      expect(
        screen.getByRole('spinbutton', { name: 'USD Exchange Rate' })
      ).toHaveValue(7.15)
    )
  })

  it('saves the edited rate and the daily auto sync switch', async () => {
    const put = vi
      .spyOn(api, 'put')
      .mockResolvedValue({ data: { success: true, message: '' } })
    renderSection()
    const user = userEvent.setup()

    const input = screen.getByRole('spinbutton', {
      name: 'USD Exchange Rate',
    })
    fireEvent.change(input, { target: { value: '7.2' } })
    await user.click(screen.getByRole('switch', { name: 'Daily auto sync' }))
    await user.click(screen.getByRole('button', { name: 'Save Changes' }))

    await waitFor(() =>
      expect(put).toHaveBeenCalledWith('/api/option/', {
        key: 'USDExchangeRate',
        value: 7.2,
      })
    )
    expect(put).toHaveBeenCalledWith('/api/option/', {
      key: 'exchange_rate_setting.auto_sync_enabled',
      value: false,
    })
  })
})
