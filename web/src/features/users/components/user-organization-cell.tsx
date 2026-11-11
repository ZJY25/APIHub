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

import {
  findDepartment,
  findTeamName,
  useOrganizationTree,
} from '../hooks/use-organization-tree'
import type { User } from '../types'

export function UserOrganizationCell({ user }: { user: User }) {
  const { t } = useTranslation()
  const { data: tree = [] } = useOrganizationTree()
  const department = findDepartment(tree, user.department_id)
  const teamName = findTeamName(tree, user.department_id, user.team_id)
  let levelLabel = ''
  if (user.org_level === 'dept_manager') {
    levelLabel = t('Department Manager')
  } else if (user.org_level === 'team_lead') {
    levelLabel = t('Team Lead')
  }
  if (!department && !teamName && !levelLabel) {
    return <span className='text-muted-foreground text-sm'>-</span>
  }
  return (
    <div className='flex flex-col gap-0.5'>
      <span className='text-sm'>
        {[department?.name, teamName].filter(Boolean).join(' / ') || '-'}
      </span>
      {levelLabel ? (
        <span className='text-muted-foreground text-xs'>{levelLabel}</span>
      ) : null}
    </div>
  )
}
