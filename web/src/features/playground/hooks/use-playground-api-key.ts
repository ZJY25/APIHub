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
import { useQuery } from '@tanstack/react-query'
import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { fetchTokenKey, getApiKeys } from '@/features/keys/api'
import { API_KEY_STATUS } from '@/features/keys/constants'
import { handleServerError } from '@/lib/handle-server-error'
import { createServerError } from '@/lib/server-error-message'

import { loadSelectedTokenId, saveSelectedTokenId } from '../lib'
import type { PlaygroundApiKeyOption } from '../types'

/**
 * Select one of the signed-in user's API keys and resolve its plaintext value.
 *
 * Only the token id is persisted; the key itself stays in memory so requests
 * carry the selected key's model limits, quota and billing.
 */
export function usePlaygroundApiKey() {
  const { t } = useTranslation()
  const [selectedTokenId, setSelectedTokenId] =
    useState<number | null>(loadSelectedTokenId)

  const {
    data: tokenOptions,
    error: tokensError,
    isError: isTokensError,
  } = useQuery({
    queryKey: ['playground-api-key-options'],
    queryFn: async () => {
      const result = await getApiKeys({ p: 1, size: 100 })
      if (!result.success) {
        throw createServerError(result, t('Failed to load API keys'))
      }

      return (result.data?.items ?? [])
        .filter((item) => item.status === API_KEY_STATUS.ENABLED)
        .map<PlaygroundApiKeyOption>((item) => ({
          value: item.id,
          label: item.name ? `${item.name} (${item.key})` : item.key,
        }))
    },
    staleTime: 60_000,
  })

  const {
    data: apiKey,
    error: apiKeyError,
    isError: isApiKeyError,
    isLoading: isApiKeyLoading,
  } = useQuery({
    queryKey: ['playground-api-key', selectedTokenId],
    enabled: selectedTokenId != null,
    queryFn: async () => {
      const result = await fetchTokenKey(selectedTokenId as number)
      if (!result.success || !result.data?.key) {
        throw createServerError(result, t('Failed to load API keys'))
      }

      return `sk-${result.data.key}`
    },
    staleTime: Infinity,
    retry: false,
  })

  useEffect(() => {
    saveSelectedTokenId(selectedTokenId)
  }, [selectedTokenId])

  useEffect(() => {
    if (!isTokensError) return
    handleServerError(tokensError, t('Failed to load API keys'))
  }, [isTokensError, tokensError, t])

  useEffect(() => {
    if (!isApiKeyError) return
    handleServerError(apiKeyError, t('Failed to load API keys'))
  }, [apiKeyError, isApiKeyError, t])

  // Drop a persisted selection whose key no longer exists.
  useEffect(() => {
    if (selectedTokenId == null || !tokenOptions) return
    if (tokenOptions.some((option) => option.value === selectedTokenId)) return

    setSelectedTokenId(null)
  }, [selectedTokenId, tokenOptions])

  const selectToken = useCallback((tokenId: number | null) => {
    setSelectedTokenId(tokenId)
  }, [])

  return {
    apiKey: apiKey ?? null,
    selectedTokenId,
    selectToken,
    tokenOptions: tokenOptions ?? [],
    isLoadingApiKey: selectedTokenId != null && isApiKeyLoading,
  }
}
