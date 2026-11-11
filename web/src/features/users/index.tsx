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
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import type { NavigateFn } from '@/hooks/use-table-url-state'

import { UsersDeleteDialog } from './components/users-delete-dialog'
import { UsersMutateDrawer } from './components/users-mutate-drawer'
import { UsersPrimaryButtons } from './components/users-primary-buttons'
import { UsersProvider, useUsers } from './components/users-provider'
import { UsersTable } from './components/users-table'

interface UsersContentProps {
  search: Record<string, unknown>
  navigate: NavigateFn
  sidebar?: ReactNode
  title?: string
  /** Render the Role column from organizational placement instead of platform identity. */
  organizationIdentity?: boolean
  /** Hide the user id column, for example where snowflake ids are too wide. */
  hideUserId?: boolean
}

function UsersContent(props: UsersContentProps) {
  const { t } = useTranslation()
  const { open, setOpen, currentRow } = useUsers()

  return (
    <>
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Title>
          {props.title ?? t('Users')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <UsersPrimaryButtons />
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          {props.sidebar ? (
            <div className='flex h-full min-h-0 gap-3'>
              <aside className='w-64 shrink-0 overflow-auto rounded-lg border p-2'>
                {props.sidebar}
              </aside>
              <div className='min-w-0 flex-1'>
                <UsersTable
                  search={props.search}
                  navigate={props.navigate}
                  organizationIdentity={props.organizationIdentity}
                  hideUserId={props.hideUserId}
                />
              </div>
            </div>
          ) : (
            <UsersTable
              search={props.search}
              navigate={props.navigate}
              organizationIdentity={props.organizationIdentity}
              hideUserId={props.hideUserId}
            />
          )}
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <UsersMutateDrawer
        open={open === 'create' || open === 'update'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        currentRow={open === 'update' ? currentRow || undefined : undefined}
      />
      <UsersDeleteDialog />
    </>
  )
}

export function Users(props: UsersContentProps) {
  return (
    <UsersProvider>
      <UsersContent {...props} />
    </UsersProvider>
  )
}
