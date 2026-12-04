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
import type { Row } from '@tanstack/react-table'
import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it } from 'vitest'

import { ROLE } from '@/lib/roles'
import { useAuthStore, type AuthUser } from '@/stores/auth-store'

import type { User } from '../../types'
import { DataTableRowActions } from '../data-table-row-actions'
import { UsersProvider } from '../users-provider'

const target: User = {
  id: '2',
  username: 'managed-user',
  display_name: 'Managed user',
  role: 1,
  status: 1,
  quota: 0,
  used_quota: 0,
  request_count: 0,
  group: 'default',
}

function renderRowActions(currentUser: AuthUser) {
  useAuthStore.getState().auth.setUser(currentUser)
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <UsersProvider>
        <DataTableRowActions row={{ original: target } as Row<User>} />
      </UsersProvider>
    </QueryClientProvider>
  )
}

afterEach(() => {
  cleanup()
  useAuthStore.getState().auth.reset()
})

it('department managers can manage a member but cannot change roles or delete', async () => {
  renderRowActions({
    id: '3',
    username: 'dept-manager',
    role: ROLE.ADMIN,
    permissions: {
      admin_permissions: { user: { manage: true, write: false } },
    },
  })

  expect(screen.getByRole('button', { name: 'Edit' })).toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Open menu' }))
  expect(
    await screen.findByRole('menuitem', { name: 'Disable' })
  ).toBeInTheDocument()
  expect(
    screen.queryByRole('menuitem', { name: 'Promote' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('menuitem', { name: 'Demote' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('menuitem', { name: 'Delete' })
  ).not.toBeInTheDocument()
})

it('read-only viewers see no row actions', () => {
  renderRowActions({
    id: '4',
    username: 'team-lead',
    role: ROLE.ADMIN,
    permissions: {
      admin_permissions: { user: { read: true, manage: false, write: false } },
    },
  })

  expect(
    screen.queryByRole('button', { name: 'Edit' })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole('button', { name: 'Open menu' })
  ).not.toBeInTheDocument()
})
