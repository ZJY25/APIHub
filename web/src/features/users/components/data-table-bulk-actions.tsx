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
import type { Table } from '@tanstack/react-table'
import { RotateCcw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { DataTableBulkActions as BulkActionsToolbar } from '@/components/data-table'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { handleServerError } from '@/lib/handle-server-error'

import { resetUserUsage } from '../api'
import type { User } from '../types'
import { useUsers } from './users-provider'

interface DataTableBulkActionsProps {
  table: Table<User>
}

export function DataTableBulkActions({ table }: DataTableBulkActionsProps) {
  const { t } = useTranslation()
  const { triggerRefresh } = useUsers()
  const [confirmOpen, setConfirmOpen] = useState(false)
  const [resetting, setResetting] = useState(false)
  const selectedRows = table.getFilteredSelectedRowModel().rows

  const handleResetUsage = async () => {
    setResetting(true)
    try {
      const ids = selectedRows.map((row) => row.original.id)
      const result = await resetUserUsage(ids)
      if (result.success) {
        toast.success(t('Usage reset successfully'))
        triggerRefresh()
        table.resetRowSelection()
      } else {
        handleServerError(result, t('Failed to reset usage'))
      }
    } catch (error) {
      handleServerError(error, t('Failed to reset usage'))
    } finally {
      setResetting(false)
      setConfirmOpen(false)
    }
  }

  return (
    <>
      <BulkActionsToolbar table={table} entityName='user'>
        <Tooltip>
          <TooltipTrigger
            render={
              <Button
                variant='outline'
                size='icon'
                className='size-8'
                onClick={() => setConfirmOpen(true)}
                aria-label={t('Reset usage for selected users')}
              />
            }
          >
            <RotateCcw className='size-4' />
            <span className='sr-only'>{t('Reset usage for selected users')}</span>
          </TooltipTrigger>
          <TooltipContent>
            <p>{t('Reset usage for selected users')}</p>
          </TooltipContent>
        </Tooltip>
      </BulkActionsToolbar>

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={t('Reset Usage')}
        desc={t(
          'Reset accumulated usage for {{count}} selected users? Usage logs are kept, so users can still review their history.',
          { count: selectedRows.length }
        )}
        confirmText={resetting ? t('Resetting...') : t('Reset Usage')}
        handleConfirm={handleResetUsage}
      />
    </>
  )
}
