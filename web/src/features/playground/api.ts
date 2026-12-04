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
import { api, type ApiRequestConfig } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import { API_ENDPOINTS } from './constants'
import type {
  ChatCompletionRequest,
  ChatCompletionResponse,
  ModelOption,
} from './types'

type TokenModelsResponse = {
  data?: Array<{ id?: string }>
}

export function getApiKeyRequestHeaders(
  apiKey: string
): Record<string, string> {
  return {
    'Content-Type': 'application/json',
    Authorization: `Bearer ${apiKey}`,
  }
}

/**
 * Send chat completion request (non-streaming)
 *
 * With an API key the request targets the public relay endpoint, so the
 * response follows that key's model limits, quota and billing.
 */
export async function sendChatCompletion(
  payload: ChatCompletionRequest,
  signal?: AbortSignal,
  apiKey?: string | null
): Promise<ChatCompletionResponse> {
  const endpoint = apiKey
    ? API_ENDPOINTS.TOKEN_CHAT_COMPLETIONS
    : API_ENDPOINTS.CHAT_COMPLETIONS
  const res = await api.post(endpoint, payload, {
    signal,
    skipErrorHandler: true,
    skipSessionAuth: Boolean(apiKey),
    skipAuthRefresh: Boolean(apiKey),
    headers: apiKey ? getApiKeyRequestHeaders(apiKey) : undefined,
  } as ApiRequestConfig)
  return res.data
}

/**
 * Get user available models
 *
 * With an API key the list comes from the public relay endpoint, which applies
 * that key's model limits.
 */
export async function getUserModels(
  apiKey?: string | null
): Promise<ModelOption[]> {
  if (apiKey) {
    const res = await api.get(API_ENDPOINTS.TOKEN_MODELS, {
      skipErrorHandler: true,
      skipSessionAuth: true,
      skipAuthRefresh: true,
      disableDuplicate: true,
      headers: { Authorization: `Bearer ${apiKey}` },
    } as ApiRequestConfig)
    const items = (res.data as TokenModelsResponse | undefined)?.data
    if (!Array.isArray(items)) {
      return []
    }

    return items
      .map((item) => item?.id)
      .filter((id): id is string => typeof id === 'string' && id.length > 0)
      .map((id) => ({
        label: id,
        value: id,
      }))
  }

  const res = await api.get(API_ENDPOINTS.USER_MODELS)
  const { data } = res
  requireServerSuccess(data)

  if (!data.success || !Array.isArray(data.data)) {
    return []
  }

  return data.data.map((model: string) => ({
    label: model,
    value: model,
  }))
}
