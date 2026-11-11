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
import { CirclePause, CirclePlay, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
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

import {
  createDepartment,
  createTeam,
  deleteDepartment,
  deleteTeam,
  getOrganizationTree,
  setDepartmentStatus,
  setTeamStatus,
} from '../../api'
import type { OrgDepartment } from '../../types'

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  onChanged?: () => void
}

export function OrganizationManageDialog(props: Props) {
  const { t } = useTranslation()
  const [tree, setTree] = useState<OrgDepartment[]>([])
  const [departmentName, setDepartmentName] = useState('')
  const [teamName, setTeamName] = useState('')
  const [teamDepartmentId, setTeamDepartmentId] = useState(0)
  const [busy, setBusy] = useState(false)

  const reload = async () => {
    try {
      const departments = await getOrganizationTree()
      setTree(departments)
      if (
        teamDepartmentId === 0 ||
        !departments.some((department) => department.id === teamDepartmentId)
      ) {
        setTeamDepartmentId(departments[0]?.id ?? 0)
      }
    } catch (error) {
      handleServerError(error, t('Failed to load organization'))
    }
  }

  useEffect(() => {
    if (props.open) {
      void reload()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.open])

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true)
    try {
      await action()
      await reload()
      props.onChanged?.()
    } catch (error) {
      handleServerError(error, t('Operation failed'))
    } finally {
      setBusy(false)
    }
  }

  const handleAddDepartment = () => {
    if (!departmentName.trim()) return
    void run(async () => {
      requireServerSuccess(
        await createDepartment({ name: departmentName.trim() })
      )
      setDepartmentName('')
      toast.success(t('Saved successfully'))
    })
  }

  const handleAddTeam = () => {
    if (!teamName.trim() || teamDepartmentId === 0) return
    void run(async () => {
      requireServerSuccess(
        await createTeam({
          department_id: teamDepartmentId,
          name: teamName.trim(),
        })
      )
      setTeamName('')
      toast.success(t('Saved successfully'))
    })
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Organization Structure')}
      description={t('Manage departments and teams')}
      contentHeight='auto'
      bodyClassName='space-y-5'
      footer={
        <Button variant='outline' onClick={() => props.onOpenChange(false)}>
          {t('Close')}
        </Button>
      }
    >
      <div className='space-y-2'>
        <p className='text-sm font-medium'>{t('Departments')}</p>
        {tree.length === 0 && (
          <p className='text-muted-foreground text-sm'>{t('No departments yet')}</p>
        )}
        {tree.map((department) => (
          <div key={department.id} className='space-y-2 rounded-lg border p-3'>
            <div className='flex items-center justify-between gap-2'>
              <span className='text-sm font-medium'>
                {department.name}
                {department.member_count ? (
                  <span className='text-muted-foreground ml-2 text-xs font-normal'>
                    {t('{{count}} members', {
                      count: department.member_count,
                    })}
                  </span>
                ) : null}
                {department.status === 0 ? (
                  <span className='text-destructive ml-2 text-xs'>
                    {t('Disabled')}
                  </span>
                ) : null}
              </span>
              <div className='flex items-center gap-1'>
                <Button
                  variant='ghost'
                  size='icon-sm'
                  disabled={busy}
                  aria-label={
                    department.status === 0 ? t('Enable') : t('Disable')
                  }
                  onClick={() =>
                    void run(async () => {
                      requireServerSuccess(
                        await setDepartmentStatus(
                          department.id,
                          department.status === 0 ? 1 : 0
                        )
                      )
                    })
                  }
                >
                  {department.status === 0 ? (
                    <CirclePlay className='size-4' />
                  ) : (
                    <CirclePause className='text-muted-foreground size-4' />
                  )}
                </Button>
                <Button
                  variant='ghost'
                  size='icon-sm'
                  disabled={busy}
                  aria-label={t('Delete')}
                  onClick={() =>
                    void run(async () => {
                      requireServerSuccess(await deleteDepartment(department.id))
                    })
                  }
                >
                  <Trash2 className='text-destructive size-4' />
                </Button>
              </div>
            </div>
            {department.teams?.map((team) => (
              <div
                key={team.id}
                className='bg-muted/40 flex items-center justify-between gap-2 rounded-md p-2'
              >
                <span className='text-sm'>
                  {team.name}
                  {team.member_count ? (
                    <span className='text-muted-foreground ml-1 text-xs'>
                      ({team.member_count})
                    </span>
                  ) : null}
                  {team.status === 0 ? (
                    <span className='text-destructive ml-2 text-xs'>
                      {t('Disabled')}
                    </span>
                  ) : null}
                </span>
                <div className='flex items-center gap-1'>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    disabled={busy}
                    aria-label={team.status === 0 ? t('Enable') : t('Disable')}
                    onClick={() =>
                      void run(async () => {
                        requireServerSuccess(
                          await setTeamStatus(team.id, team.status === 0 ? 1 : 0)
                        )
                      })
                    }
                  >
                    {team.status === 0 ? (
                      <CirclePlay className='size-4' />
                    ) : (
                      <CirclePause className='text-muted-foreground size-4' />
                    )}
                  </Button>
                  <Button
                    variant='ghost'
                    size='icon-sm'
                    disabled={busy}
                    aria-label={t('Delete')}
                    onClick={() =>
                      void run(async () => {
                        requireServerSuccess(await deleteTeam(team.id))
                      })
                    }
                  >
                    <Trash2 className='text-destructive size-4' />
                  </Button>
                </div>
              </div>
            ))}
          </div>
        ))}
        <div className='flex flex-wrap items-end gap-2 border-t pt-3'>
          <Input
            value={departmentName}
            onChange={(event) => setDepartmentName(event.target.value)}
            placeholder={t('Department name')}
            className='w-48'
          />
          <Button disabled={busy} onClick={handleAddDepartment}>
            {t('Add')}
          </Button>
        </div>
      </div>

      <div className='space-y-2 border-t pt-4'>
        <p className='text-sm font-medium'>{t('Teams')}</p>
        <div className='flex flex-wrap items-end gap-2'>
          <Select
            items={tree.map((department) => ({
              value: String(department.id),
              label: department.name,
            }))}
            value={String(teamDepartmentId)}
            onValueChange={(value) =>
              value !== null && setTeamDepartmentId(Number.parseInt(value))
            }
            disabled={tree.length === 0}
          >
            <SelectTrigger className='w-40'>
              <SelectValue placeholder={t('Department')} />
            </SelectTrigger>
            <SelectContent alignItemWithTrigger={false}>
              <SelectGroup>
                {tree.map((department) => (
                  <SelectItem key={department.id} value={String(department.id)}>
                    {department.name}
                  </SelectItem>
                ))}
              </SelectGroup>
            </SelectContent>
          </Select>
          <Input
            value={teamName}
            onChange={(event) => setTeamName(event.target.value)}
            placeholder={t('Team name')}
            className='w-48'
          />
          <Button disabled={busy || tree.length === 0} onClick={handleAddTeam}>
            {t('Add')}
          </Button>
        </div>
      </div>
    </Dialog>
  )
}
