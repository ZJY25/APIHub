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
import { ChevronRight, Building2, Users } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import { cn } from '@/lib/utils'

import { useOrganizationTree } from '../../users/hooks/use-organization-tree'
import type { OrgDepartment, OrgTeam } from '../../users/types'

/** Selection encoded as the department and team search parameters. */
export interface OrganizationSelection {
  department: string
  team: string
}

interface Props {
  selection: OrganizationSelection
  onSelect: (selection: OrganizationSelection) => void
}

const UNSELECTED: OrganizationSelection = { department: '', team: '' }

export function OrganizationTreeNav(props: Props) {
  const { t } = useTranslation()
  const { data: tree = [], isLoading } = useOrganizationTree()

  if (isLoading) {
    return (
      <p className='text-muted-foreground p-2 text-sm'>{t('Loading...')}</p>
    )
  }

  return (
    <nav className='space-y-0.5' aria-label={t('Organization')}>
      <TreeRow
        label={t('All Users')}
        icon={<Users className='size-3.5' />}
        active={isSelected(props.selection, UNSELECTED)}
        onClick={() => props.onSelect(UNSELECTED)}
      />
      {tree.map((department) => (
        <DepartmentNode
          key={department.id}
          department={department}
          selection={props.selection}
          onSelect={props.onSelect}
        />
      ))}
      <div className='mt-1 border-t pt-1'>
        <TreeRow
          label={t('Unassigned')}
          icon={<Building2 className='size-3.5' />}
          active={props.selection.department === '0'}
          onClick={() => props.onSelect({ department: '0', team: '' })}
        />
      </div>
      {tree.length === 0 ? (
        <p className='text-muted-foreground p-2 text-xs'>
          {t('No departments yet')}
        </p>
      ) : null}
    </nav>
  )
}

function DepartmentNode(props: {
  department: OrgDepartment
  selection: OrganizationSelection
  onSelect: (selection: OrganizationSelection) => void
}) {
  const { t } = useTranslation()
  const departmentId = String(props.department.id)
  const [open, setOpen] = useState(true)
  const teams = props.department.teams ?? []
  const assignedToTeams = teams.reduce(
    (total, team) => total + (team.member_count ?? 0),
    0
  )
  const withoutTeam = Math.max(
    (props.department.member_count ?? 0) - assignedToTeams,
    0
  )
  const departmentSelected =
    props.selection.department === departmentId && props.selection.team === ''

  return (
    <Collapsible open={open} onOpenChange={setOpen}>
      <div className='flex items-center gap-0.5'>
        <CollapsibleTrigger
          className='text-muted-foreground hover:bg-muted/60 rounded p-1'
          aria-label={t('Expand')}
        >
          <ChevronRight
            className={cn('size-3.5 transition-transform', open && 'rotate-90')}
          />
        </CollapsibleTrigger>
        <TreeRow
          className='flex-1'
          label={props.department.name}
          count={props.department.member_count}
          active={departmentSelected}
          onClick={() =>
            props.onSelect({ department: departmentId, team: '' })
          }
        />
      </div>
      <CollapsibleContent className='ml-4 space-y-0.5 border-l pl-1.5'>
        {teams.map((team) => (
          <TeamRow
            key={team.id}
            team={team}
            departmentId={departmentId}
            selection={props.selection}
            onSelect={props.onSelect}
          />
        ))}
        {withoutTeam > 0 || teams.length > 0 ? (
          <TreeRow
            label={t('No team')}
            count={withoutTeam}
            active={
              props.selection.department === departmentId &&
              props.selection.team === '0'
            }
            onClick={() =>
              props.onSelect({ department: departmentId, team: '0' })
            }
          />
        ) : null}
      </CollapsibleContent>
    </Collapsible>
  )
}

function TeamRow(props: {
  team: OrgTeam
  departmentId: string
  selection: OrganizationSelection
  onSelect: (selection: OrganizationSelection) => void
}) {
  const teamId = String(props.team.id)
  return (
    <TreeRow
      label={props.team.name}
      count={props.team.member_count}
      active={
        props.selection.department === props.departmentId &&
        props.selection.team === teamId
      }
      onClick={() =>
        props.onSelect({ department: props.departmentId, team: teamId })
      }
    />
  )
}

function TreeRow(props: {
  label: string
  icon?: React.ReactNode
  count?: number
  active?: boolean
  className?: string
  onClick: () => void
}) {
  return (
    <button
      type='button'
      onClick={props.onClick}
      aria-current={props.active ? 'true' : undefined}
      className={cn(
        'flex w-full items-center gap-1.5 rounded px-2 py-1.5 text-left text-sm',
        props.active ? 'bg-muted font-medium' : 'hover:bg-muted/60',
        props.className
      )}
    >
      {props.icon}
      <span className='min-w-0 flex-1 truncate'>{props.label}</span>
      {typeof props.count === 'number' && props.count > 0 ? (
        <span className='text-muted-foreground text-xs'>{props.count}</span>
      ) : null}
    </button>
  )
}

function isSelected(
  current: OrganizationSelection,
  target: OrganizationSelection
): boolean {
  return current.department === target.department && current.team === target.team
}
