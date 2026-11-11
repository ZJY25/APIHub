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
import { useTranslation } from 'react-i18next'

import type { NavigateFn } from '@/hooks/use-table-url-state'

import { Users } from '../../users'
import type { UsersSearch } from '../../users/lib/users-search'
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

/**
 * Organization workspace: the department/team tree drives the user table, so
 * users can be managed directly inside their organizational context.
 */
export function OrganizationPage(props: Props) {
  const { t } = useTranslation()
  const selection = toSelection(props.search)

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
      search={props.search as Record<string, unknown>}
      navigate={props.navigate}
      organizationIdentity
      hideUserId
      sidebar={
        <OrganizationTreeNav selection={selection} onSelect={handleSelect} />
      }
    />
  )
}
