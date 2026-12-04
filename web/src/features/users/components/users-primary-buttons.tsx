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
import { Plus, RotateCcw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { hasPermission } from '@/lib/admin-permissions'
import { useAuthStore } from '@/stores/auth-store'

import { UsageResetSettingsDialog } from './dialogs/usage-reset-settings-dialog'
import { useUsers } from './users-provider'

export function UsersPrimaryButtons() {
  return (
    <div className='flex gap-2'>
      <UsageResetButton />
      <AddUserButton />
    </div>
  )
}

function UsageResetButton() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const { triggerRefresh } = useUsers()
  const [open, setOpen] = useState(false)

  const canManage =
    hasPermission(user, 'user', 'manage') ||
    hasPermission(user, 'user', 'write')
  // The dialog reads and writes global options, so option permissions are
  // required in addition to user management.
  const canConfigure =
    hasPermission(user, 'option', 'read') &&
    hasPermission(user, 'option', 'write')

  if (!canManage || !canConfigure) {
    return null
  }

  return (
    <>
      <Button variant='outline' size='sm' onClick={() => setOpen(true)}>
        <RotateCcw className='h-4 w-4' />
        {t('Usage Reset')}
      </Button>
      <UsageResetSettingsDialog
        open={open}
        onOpenChange={setOpen}
        onResetAllSuccess={triggerRefresh}
      />
    </>
  )
}

function AddUserButton() {
  const { t } = useTranslation()
  const user = useAuthStore((state) => state.auth.user)
  const { setOpen, setCurrentRow } = useUsers()

  if (!hasPermission(user, 'user', 'write')) {
    return null
  }

  const handleCreate = () => {
    setCurrentRow(null)
    setOpen('create')
  }

  return (
    <Button size='sm' onClick={handleCreate}>
      <Plus className='h-4 w-4' />
      {t('Add User')}
    </Button>
  )
}
