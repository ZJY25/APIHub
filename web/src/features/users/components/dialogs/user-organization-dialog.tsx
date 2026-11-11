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
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { getOrganizationTree, updateUserOrganization } from '../../api'
import type { OrgDepartment, User } from '../../types'

const ORG_LEVELS = [
  { value: 'member', labelKey: 'Regular User' },
  { value: 'team_lead', labelKey: 'Team Lead' },
  { value: 'dept_manager', labelKey: 'Department Manager' },
]

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: User | null
  onSuccess?: () => void
}

export function UserOrganizationDialog(props: Props) {
  const { t } = useTranslation()
  const [tree, setTree] = useState<OrgDepartment[]>([])
  const [level, setLevel] = useState('member')
  const [departmentId, setDepartmentId] = useState(0)
  const [teamId, setTeamId] = useState(0)
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    if (!props.open) return
    let cancelled = false
    getOrganizationTree()
      .then((departments) => {
        if (cancelled) return
        setTree(departments)
        setLevel(props.user?.org_level || 'member')
        setDepartmentId(props.user?.department_id ?? 0)
        setTeamId(props.user?.team_id ?? 0)
      })
      .catch((error) => handleServerError(error, t('Failed to load organization')))
    return () => {
      cancelled = true
    }
  }, [props.open, props.user, t])

  const teams =
    tree.find((department) => department.id === departmentId)?.teams ?? []

  const selectedTeam = teams.find((team) => team.id === teamId)
  const membershipChanged =
    departmentId !== (props.user?.department_id ?? 0) ||
    teamId !== (props.user?.team_id ?? 0)
  const levelSelectionValid =
    level === 'member' ||
    (level === 'dept_manager' && departmentId > 0) ||
    (level === 'team_lead' && departmentId > 0 && teamId > 0)

  const handleDepartmentChange = (value: string) => {
    const next = Number.parseInt(value)
    setDepartmentId(next)
    if (!teams.some((team) => team.id === teamId)) {
      setTeamId(0)
    }
  }

  const handleSave = async () => {
    if (!props.user) return
    setLoading(true)
    try {
      const result = await updateUserOrganization(props.user.id, {
        org_level: level === 'member' ? '' : level,
        department_id: departmentId,
        team_id: teamId,
      })
      requireServerSuccess(result)
      toast.success(t('Saved successfully'))
      props.onOpenChange(false)
      props.onSuccess?.()
    } catch (error) {
      handleServerError(error, t('Save failed'))
    } finally {
      setLoading(false)
    }
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Organization')}
      description={t('Assign a level, department and team to {{username}}', {
        username: props.user?.username ?? '',
      })}
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button onClick={handleSave} disabled={loading || !levelSelectionValid}>
            {loading ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <div className='space-y-2'>
        <p className='text-sm font-medium'>{t('Organization Level')}</p>
        <Select
          items={ORG_LEVELS.map((item) => ({
            value: item.value,
            label: t(item.labelKey),
          }))}
          value={level}
          onValueChange={(value) => value !== null && setLevel(value)}
        >
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectGroup>
              {ORG_LEVELS.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {t(item.labelKey)}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      </div>

      <div className='space-y-2'>
        <p className='text-sm font-medium'>{t('Department')}</p>
        <Select
          items={[
            { value: '0', label: t('None') },
            ...tree.map((department) => ({
              value: String(department.id),
              label: department.name,
            })),
          ]}
          value={String(departmentId)}
          onValueChange={(value) =>
            value !== null && handleDepartmentChange(value)
          }
        >
          <SelectTrigger>
            <SelectValue placeholder={t('None')} />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectGroup>
              <SelectItem value='0'>{t('None')}</SelectItem>
              {tree.map((department) => (
                <SelectItem key={department.id} value={String(department.id)}>
                  {department.name}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      </div>

      <div className='space-y-2'>
        <p className='text-sm font-medium'>{t('Team')}</p>
        <Select
          items={[
            { value: '0', label: t('None') },
            ...teams.map((team) => ({
              value: String(team.id),
              label: team.name,
            })),
          ]}
          value={String(teamId)}
          onValueChange={(value) =>
            value !== null && setTeamId(Number.parseInt(value))
          }
          disabled={teams.length === 0}
        >
          <SelectTrigger>
            <SelectValue placeholder={t('None')} />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectGroup>
              <SelectItem value='0'>{t('None')}</SelectItem>
              {teams.map((team) => (
                <SelectItem key={team.id} value={String(team.id)}>
                  {team.name}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
      </div>

      {membershipChanged && selectedTeam ? (
        <div className='bg-muted/40 rounded-md p-2 text-xs'>
          <p>
            {t('Members of {{team}} are billed at the standard rate', {
              team: selectedTeam.name,
            })}
          </p>
        </div>
      ) : null}
    </Dialog>
  )
}
