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
import { CirclePause, CirclePlay, Plus, UserMinus } from 'lucide-react'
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
import { formatQuota } from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import {
  addProjectMember,
  allocateProjectQuota,
  createProject,
  getOrganizationTree,
  getProjects,
  removeProjectMember,
  setProjectStatus,
} from '../../api'
import type { OrgDepartment, Project } from '../../types'

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  onChanged?: () => void
  canWrite?: boolean
}

/**
 * Project workspace: projects are funded by one department while members may
 * come from any department, so creation only requires the funding department.
 */
export function ProjectsDialog(props: Props) {
  const { t } = useTranslation()
  const [projects, setProjects] = useState<Project[]>([])
  const [departments, setDepartments] = useState<OrgDepartment[]>([])
  const [name, setName] = useState('')
  const [departmentId, setDepartmentId] = useState(0)
  const [busy, setBusy] = useState(false)

  const reload = async () => {
    try {
      const [nextProjects, nextDepartments] = await Promise.all([
        getProjects(),
        getOrganizationTree(),
      ])
      setProjects(nextProjects)
      setDepartments(nextDepartments)
      if (
        departmentId === 0 ||
        !nextDepartments.some((department) => department.id === departmentId)
      ) {
        setDepartmentId(nextDepartments[0]?.id ?? 0)
      }
    } catch (error) {
      handleServerError(error, t('Failed to load projects'))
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

  const handleCreate = () => {
    if (!name.trim() || departmentId === 0) return
    void run(async () => {
      requireServerSuccess(
        await createProject({
          name: name.trim(),
          department_id: departmentId,
        })
      )
      setName('')
      toast.success(t('Saved successfully'))
    })
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Projects')}
      description={t('Projects are funded by a department and can include members from any department')}
      contentHeight='auto'
      bodyClassName='space-y-5'
      footer={
        <Button variant='outline' onClick={() => props.onOpenChange(false)}>
          {t('Close')}
        </Button>
      }
    >
      {projects.length === 0 ? (
        <p className='text-muted-foreground text-sm'>{t('No projects yet')}</p>
      ) : null}
      {projects.map((project) => (
        <ProjectCard
          key={project.id}
          project={project}
          departmentName={
            departments.find(
              (department) => department.id === project.department_id
            )?.name ?? ''
          }
          busy={busy}
          canWrite={props.canWrite === true}
          onRun={run}
        />
      ))}

      {props.canWrite ? (
        <div className='flex flex-wrap items-end gap-2 border-t pt-3'>
        <Input
          value={name}
          onChange={(event) => setName(event.target.value)}
          placeholder={t('Project name')}
          className='w-48'
        />
        <Select
          items={departments.map((department) => ({
            value: String(department.id),
            label: department.name,
          }))}
          value={String(departmentId)}
          onValueChange={(value) =>
            value !== null && setDepartmentId(Number.parseInt(value))
          }
          disabled={departments.length === 0}
        >
          <SelectTrigger className='w-40'>
            <SelectValue placeholder={t('Department')} />
          </SelectTrigger>
          <SelectContent alignItemWithTrigger={false}>
            <SelectGroup>
              {departments.map((department) => (
                <SelectItem key={department.id} value={String(department.id)}>
                  {department.name}
                </SelectItem>
              ))}
            </SelectGroup>
          </SelectContent>
        </Select>
        <Button disabled={busy || departments.length === 0} onClick={handleCreate}>
          <Plus className='h-4 w-4' />
          {t('Add')}
        </Button>
        </div>
      ) : null}
    </Dialog>
  )
}

function ProjectCard(props: {
  project: Project
  departmentName: string
  busy: boolean
  canWrite: boolean
  onRun: (action: () => Promise<unknown>) => Promise<void>
}) {
  const { t } = useTranslation()
  const [amount, setAmount] = useState('')
  const [memberId, setMemberId] = useState('')
  const project = props.project

  const handleAllocate = () => {
    const value = Number.parseInt(amount, 10)
    if (!Number.isFinite(value) || value <= 0) return
    void props.onRun(async () => {
      requireServerSuccess(await allocateProjectQuota(project.id, { amount: value }))
      setAmount('')
      toast.success(t('Saved successfully'))
    })
  }

  const handleAddMember = () => {
    const value = memberId.trim()
    if (!/^\d+$/.test(value) || Number(value) <= 0) return
    void props.onRun(async () => {
      requireServerSuccess(
        await addProjectMember(project.id, { user_id: value, role: 'member' })
      )
      setMemberId('')
      toast.success(t('Saved successfully'))
    })
  }

  return (
    <div className='space-y-2 rounded-lg border p-3'>
      <div className='flex items-center justify-between gap-2'>
        <span className='text-sm font-medium'>
          {project.name}
          <span className='text-muted-foreground ml-2 text-xs font-normal'>
            {props.departmentName}
          </span>
          {project.status === 0 ? (
            <span className='text-destructive ml-2 text-xs'>
              {t('Closed')}
            </span>
          ) : null}
        </span>
        <Button
          variant='ghost'
          size='icon-sm'
          disabled={props.busy || !props.canWrite}
          aria-label={project.status === 0 ? t('Reopen') : t('Close project')}
          onClick={() =>
            void props.onRun(async () => {
              requireServerSuccess(
                await setProjectStatus(project.id, project.status === 0 ? 1 : 0)
              )
            })
          }
        >
          {project.status === 0 ? (
            <CirclePlay className='size-4' />
          ) : (
            <CirclePause className='text-muted-foreground size-4' />
          )}
        </Button>
      </div>

      <p className='text-muted-foreground text-xs'>
        {t('Budget')}: {formatQuota(project.quota_budget)} · {t('Remaining')}:{' '}
        {formatQuota(project.quota_remaining)}
      </p>

      <div className='flex flex-wrap items-center gap-2'>
        {project.members.length === 0 ? (
          <span className='text-muted-foreground text-xs'>
            {t('No members yet')}
          </span>
        ) : (
          project.members.map((member) => (
            <span
              key={member.user_id}
              className='bg-muted/50 flex items-center gap-1 rounded px-2 py-1 text-xs'
            >
              {member.display_name || member.username}
              <button
                type='button'
                aria-label={t('Remove member')}
                disabled={props.busy || !props.canWrite}
                onClick={() =>
                  void props.onRun(async () => {
                    requireServerSuccess(
                      await removeProjectMember(project.id, member.user_id)
                    )
                  })
                }
              >
                <UserMinus className='text-muted-foreground size-3' />
              </button>
            </span>
          ))
        )}
      </div>

      {props.canWrite ? (
        <div className='flex flex-wrap items-end gap-2'>
        <Input
          value={amount}
          onChange={(event) => setAmount(event.target.value)}
          inputMode='numeric'
          placeholder={t('Quota amount')}
          className='w-32'
        />
        <Button size='sm' variant='outline' disabled={props.busy} onClick={handleAllocate}>
          {t('Allocate quota')}
        </Button>
        <Input
          value={memberId}
          onChange={(event) => setMemberId(event.target.value)}
          inputMode='numeric'
          placeholder={t('User ID')}
          className='w-28'
        />
        <Button size='sm' variant='outline' disabled={props.busy} onClick={handleAddMember}>
          {t('Add member')}
        </Button>
        </div>
      ) : null}
    </div>
  )
}
