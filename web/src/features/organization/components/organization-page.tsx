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
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import type { NavigateFn } from '@/hooks/use-table-url-state'

import { Users } from '../../users'
import { UsersTable } from '../../users/components/users-table'
import type { UsersSearch } from '../../users/lib/users-search'
import { OrganizationStructure } from './organization-structure'
import {
  OrganizationTreeNav,
  type OrganizationSelection,
} from './organization-tree-nav'

interface Props {
  search: UsersSearch
  navigate: NavigateFn
}

function toSelection(search: UsersSearch): OrganizationSelection {
  return {
    department: search.department?.[0] ?? '',
    team: search.team?.[0] ?? '',
  }
}

type OrganizationTab = 'users' | 'structure'

/**
 * Organization workspace: the department/team tree drives the user table, while
 * a separate tab manages the organization structure itself.
 */
export function OrganizationPage(props: Props) {
  const { t } = useTranslation()
  const [tab, setTab] = useState<OrganizationTab>('users')
  const selection = toSelection(props.search)
  const search = props.search as Record<string, unknown>

  const handleSelect = (next: OrganizationSelection) => {
    props.navigate({
      search: (prev) => ({
        ...(prev as Record<string, unknown>),
        page: undefined,
        department: next.department === '' ? undefined : [next.department],
        team: next.team === '' ? undefined : [next.team],
      }),
    })
  }

  return (
    <Users
      title={t('Organization')}
      search={search}
      navigate={props.navigate}
      organizationIdentity
      hideUserId
      showPrimaryActions={tab === 'users'}
      workspace={
        <Tabs
          value={tab}
          onValueChange={(value) =>
            setTab(value === 'structure' ? 'structure' : 'users')
          }
          className='flex h-full min-h-0 flex-col gap-3'
        >
          <TabsList className='max-w-full flex-wrap justify-start group-data-horizontal/tabs:h-auto'>
            <TabsTrigger value='users'>{t('Users')}</TabsTrigger>
            <TabsTrigger value='structure'>
              {t('Organization Structure')}
            </TabsTrigger>
          </TabsList>
          <TabsContent value='users' className='min-h-0 flex-1'>
            <div className='flex h-full min-h-0 gap-3'>
              <aside className='w-64 shrink-0 overflow-auto rounded-lg border p-2'>
                <OrganizationTreeNav
                  selection={selection}
                  onSelect={handleSelect}
                />
              </aside>
              <div className='min-w-0 flex-1'>
                <UsersTable
                  search={search}
                  navigate={props.navigate}
                  organizationIdentity
                  hideUserId
                />
              </div>
            </div>
          </TabsContent>
          <TabsContent value='structure' className='min-h-0 flex-1'>
            <OrganizationStructure />
          </TabsContent>
        </Tabs>
      }
    />
  )
}
