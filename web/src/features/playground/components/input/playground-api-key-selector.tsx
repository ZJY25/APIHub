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
import { KeyRoundIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'

import type { PlaygroundApiKeyOption } from '../../types'

const SESSION_VALUE = 'session'

type PlaygroundApiKeySelectorProps = {
  options: PlaygroundApiKeyOption[]
  value: number | null
  onChange: (tokenId: number | null) => void
  disabled?: boolean
  isLoading?: boolean
}

export function PlaygroundApiKeySelector({
  options,
  value,
  onChange,
  disabled = false,
  isLoading = false,
}: PlaygroundApiKeySelectorProps) {
  const { t } = useTranslation()
  const items = [
    { value: SESSION_VALUE, label: t('Session (no API key)') },
    ...options.map((option) => ({
      value: String(option.value),
      label: option.label,
    })),
  ]

  return (
    <Select
      disabled={disabled || isLoading}
      items={items}
      value={value == null ? SESSION_VALUE : String(value)}
      onValueChange={(next) => {
        if (next == null) return
        onChange(next === SESSION_VALUE ? null : Number(next))
      }}
    >
      <SelectTrigger
        aria-label={t('API key')}
        className='h-8 max-w-40 gap-2 md:max-w-56'
        size='sm'
      >
        <KeyRoundIcon className='text-muted-foreground size-4 shrink-0' />
        <SelectValue />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false}>
        <SelectGroup>
          {items.map((item) => (
            <SelectItem key={item.value} value={item.value}>
              {item.label}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  )
}
