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
import { describe, expect, it } from 'vitest'

import type { Channel } from '../../types'
import {
  CHANNEL_FORM_DEFAULT_VALUES,
  channelFormSchema,
  transformChannelToFormDefaults,
  transformFormDataToCreatePayload,
} from '../channel-form'

const modelPrices = '{"gpt-4o":{"input":2.5,"output":10}}'

function channelFixture(settings: string): Channel {
  return {
    id: 1,
    type: 1,
    key: '',
    status: 1,
    name: 'priced-channel',
    created_time: 1,
    test_time: 0,
    response_time: 0,
    balance: 0,
    balance_updated_time: 0,
    models: 'gpt-4o',
    department_ids: [],
    used_quota: 0,
    other: '',
    other_info: '',
    remark: '',
    max_input_tokens: 0,
    channel_info: {
      is_multi_key: false,
      multi_key_size: 0,
      multi_key_polling_index: 0,
      multi_key_mode: 'random',
    },
    settings,
  }
}

describe('channel model price records', () => {
  it('stores the JSON snapshot in channel settings on create', () => {
    const payload = transformFormDataToCreatePayload({
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'priced-channel',
      models: 'gpt-4o',
      model_prices: modelPrices,
    })
    const stored = JSON.parse(String(payload.channel.settings))
    expect(stored.model_prices).toBe(modelPrices)
  })

  it('restores the recorded snapshot when editing a channel', () => {
    const form = transformChannelToFormDefaults(
      channelFixture(JSON.stringify({ model_prices: modelPrices }))
    )
    expect(form.model_prices).toBe(modelPrices)
  })

  it('rejects invalid pricing JSON', () => {
    const result = channelFormSchema.safeParse({
      ...CHANNEL_FORM_DEFAULT_VALUES,
      name: 'priced-channel',
      models: 'gpt-4o',
      model_prices: '{"gpt-4o":',
    })
    expect(result.success).toBe(false)
  })
})
