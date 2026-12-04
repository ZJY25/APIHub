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
import { useQueryClient } from '@tanstack/react-query'
import { CirclePause, CirclePlay, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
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
  setDepartmentStatus,
  setTeamStatus,
} from '../../users/api'
import {
  ORGANIZATION_TREE_QUERY_KEY,
  useOrganizationTree,
} from '../../users/hooks/use-organization-tree'

/**
 * Full-page department and team management for the organization workspace.
 */
export function OrganizationStructure() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { data: tree = [], isLoading } = useOrganizationTree()
  const [departmentName, setDepartmentName] = useState('')
  const [teamName, setTeamName] = useState('')
  const [teamDepartmentId, setTeamDepartmentId] = useState(0)
  const [busy, setBusy] = useState(false)

  const selectedDepartmentId = tree.some(
    (department) => department.id === teamDepartmentId
  )
    ? teamDepartmentId
    : (tree[0]?.id ?? 0)

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true)
    try {
      await action()
      await queryClient.invalidateQueries({
        queryKey: ORGANIZATION_TREE_QUERY_KEY,
      })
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
    if (!teamName.trim() || selectedDepartmentId === 0) return
    void run(async () => {
      requireServerSuccess(
        await createTeam({
          department_id: selectedDepartmentId,
          name: teamName.trim(),
        })
      )
      setTeamName('')
      toast.success(t('Saved successfully'))
    })
  }

  return (
    <div className='h-full overflow-auto'>
      <div className='grid gap-4 pb-4 lg:grid-cols-[minmax(0,1fr)_20rem]'>
        <Card>
          <CardHeader>
            <CardTitle>{t('Departments')}</CardTitle>
          </CardHeader>
          <CardContent className='space-y-3'>
            <div className='flex flex-wrap items-center gap-2'>
              <Input
                value={departmentName}
                onChange={(event) => setDepartmentName(event.target.value)}
                placeholder={t('Department name')}
                aria-label={t('Department name')}
                className='max-w-64 min-w-40 flex-1'
              />
              <Button disabled={busy} onClick={handleAddDepartment}>
                {t('Add')}
              </Button>
            </div>

            {isLoading ? (
              <p className='text-muted-foreground text-sm'>{t('Loading...')}</p>
            ) : null}
            {!isLoading && tree.length === 0 ? (
              <p className='text-muted-foreground text-sm'>
                {t('No departments yet')}
              </p>
            ) : null}

            <div className='space-y-2'>
              {tree.map((department) => (
                <div
                  key={department.id}
                  className='space-y-2 rounded-lg border p-3'
                >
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
                            requireServerSuccess(
                              await deleteDepartment(department.id)
                            )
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
                          aria-label={
                            team.status === 0 ? t('Enable') : t('Disable')
                          }
                          onClick={() =>
                            void run(async () => {
                              requireServerSuccess(
                                await setTeamStatus(
                                  team.id,
                                  team.status === 0 ? 1 : 0
                                )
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
            </div>
          </CardContent>
        </Card>

        <Card className='h-fit'>
          <CardHeader>
            <CardTitle>{t('Teams')}</CardTitle>
          </CardHeader>
          <CardContent className='space-y-3'>
            <Select
              items={tree.map((department) => ({
                value: String(department.id),
                label: department.name,
              }))}
              value={String(selectedDepartmentId)}
              onValueChange={(value) =>
                value !== null && setTeamDepartmentId(Number.parseInt(value))
              }
              disabled={tree.length === 0}
            >
              <SelectTrigger className='w-full'>
                <SelectValue placeholder={t('Department')} />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                <SelectGroup>
                  {tree.map((department) => (
                    <SelectItem
                      key={department.id}
                      value={String(department.id)}
                    >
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
              aria-label={t('Team name')}
            />
            <Button
              className='w-full'
              disabled={busy || tree.length === 0}
              onClick={handleAddTeam}
            >
              {t('Add')}
            </Button>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
