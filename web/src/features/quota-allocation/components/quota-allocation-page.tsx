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
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Dialog } from '@/components/dialog'
import { SectionPageLayout } from '@/components/layout'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { getCurrencyLabel } from '@/lib/currency'
import {
  formatQuota,
  getEditableQuotaStep,
  parseQuotaFromDollars,
  quotaUnitsToEditableAmount,
} from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import {
  allocateTeamQuota,
  getQuotaOverview,
  grantDepartmentMemberQuota,
  grantDepartmentMembersQuota,
  grantMemberQuota,
  grantMembersQuota,
  revokeDepartmentMemberQuota,
  revokeDepartmentMembersQuota,
  revokeMemberQuota,
  revokeMembersQuota,
  revokeTeamQuota,
  setDepartmentBudget,
  setDepartmentMemberAllocationMode,
  setMemberAllocationMode,
  setTeamAllocationMode,
} from '../api'
import type {
  AllocationMode,
  QuotaDepartment,
  QuotaMember,
  QuotaTeam,
} from '../types'
import { QuotaMemberList } from './quota-member-list'

type PendingAction =
  | { kind: 'budget'; department: QuotaDepartment }
  | { kind: 'allocate'; department: QuotaDepartment; team: QuotaTeam }
  | { kind: 'grant'; department: QuotaDepartment; team: QuotaTeam; member: QuotaMember }
  | { kind: 'revoke-team'; department: QuotaDepartment; team: QuotaTeam }
  | { kind: 'revoke-member'; department: QuotaDepartment; team: QuotaTeam; member: QuotaMember }
  | {
      kind: 'grant-batch'
      department: QuotaDepartment
      team: QuotaTeam
      members: QuotaMember[]
    }
  | {
      kind: 'revoke-batch'
      department: QuotaDepartment
      team: QuotaTeam
      members: QuotaMember[]
    }
  | {
      kind: 'grant-department-member'
      department: QuotaDepartment
      member: QuotaMember
    }
  | {
      kind: 'revoke-department-member'
      department: QuotaDepartment
      member: QuotaMember
    }
  | {
      kind: 'grant-department-batch'
      department: QuotaDepartment
      members: QuotaMember[]
    }
  | {
      kind: 'revoke-department-batch'
      department: QuotaDepartment
      members: QuotaMember[]
    }

type ModeTarget =
  | { scope: 'team'; team: QuotaTeam }
  | { scope: 'member'; team: QuotaTeam; member: QuotaMember }
  | {
      scope: 'department-member'
      department: QuotaDepartment
      member: QuotaMember
    }

const QUOTA_OVERVIEW_KEY = ['quota-allocation']

export function QuotaAllocationPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { data: departments = [], isLoading } = useQuery({
    queryKey: QUOTA_OVERVIEW_KEY,
    queryFn: getQuotaOverview,
  })
  const [pending, setPending] = useState<PendingAction | null>(null)
  const [selection, setSelection] = useState<Record<number, string[]>>({})
  const [modeTarget, setModeTarget] = useState<ModeTarget | null>(null)
  const [modeBusy, setModeBusy] = useState(false)

  const toggleMemberSelection = (
    teamId: number,
    memberId: string,
    checked: boolean
  ) => {
    setSelection((current) => {
      const ids = current[teamId] ?? []
      let next = ids.filter((id) => id !== memberId)
      if (checked) {
        next = ids.includes(memberId) ? ids : [...ids, memberId]
      }
      return { ...current, [teamId]: next }
    })
  }

  const toggleTeamSelection = (
    teamId: number,
    memberIds: string[],
    checked: boolean
  ) => {
    setSelection((current) => ({
      ...current,
      [teamId]: checked ? memberIds : [],
    }))
  }

  const submit = async (amount: number, all: boolean) => {
    if (!pending || (!all && amount <= 0)) return
    try {
      if (pending.kind === 'budget') {
        requireServerSuccess(
          await setDepartmentBudget(pending.department.id, amount, all)
        )
      } else if (pending.kind === 'allocate') {
        requireServerSuccess(
          await allocateTeamQuota(pending.team.id, amount, all)
        )
      } else if (pending.kind === 'grant') {
        requireServerSuccess(
          await grantMemberQuota(pending.team.id, pending.member.id, amount, all)
        )
      } else if (pending.kind === 'revoke-team') {
        requireServerSuccess(await revokeTeamQuota(pending.team.id, amount, all))
      } else if (pending.kind === 'revoke-member') {
        requireServerSuccess(
          await revokeMemberQuota(pending.team.id, pending.member.id, amount, all)
        )
      } else if (pending.kind === 'grant-batch') {
        requireServerSuccess(
          await grantMembersQuota(
            pending.team.id,
            pending.members.map((member) => member.id),
            amount
          )
        )
      } else if (pending.kind === 'revoke-batch') {
        requireServerSuccess(
          await revokeMembersQuota(
            pending.team.id,
            pending.members.map((member) => member.id),
            amount
          )
        )
      } else if (pending.kind === 'grant-department-member') {
        requireServerSuccess(
          await grantDepartmentMemberQuota(
            pending.department.id,
            pending.member.id,
            amount,
            all
          )
        )
      } else if (pending.kind === 'revoke-department-member') {
        requireServerSuccess(
          await revokeDepartmentMemberQuota(
            pending.department.id,
            pending.member.id,
            amount,
            all
          )
        )
      } else if (pending.kind === 'grant-department-batch') {
        requireServerSuccess(
          await grantDepartmentMembersQuota(
            pending.department.id,
            pending.members.map((member) => member.id),
            amount
          )
        )
      } else if (pending.kind === 'revoke-department-batch') {
        requireServerSuccess(
          await revokeDepartmentMembersQuota(
            pending.department.id,
            pending.members.map((member) => member.id),
            amount
          )
        )
      }
      await queryClient.invalidateQueries({ queryKey: QUOTA_OVERVIEW_KEY })
      if (pending.kind === 'grant-batch' || pending.kind === 'revoke-batch') {
        setSelection((current) => ({ ...current, [pending.team.id]: [] }))
      }
      if (
        pending.kind === 'grant-department-batch' ||
        pending.kind === 'revoke-department-batch'
      ) {
        setSelection((current) => ({
          ...current,
          [-pending.department.id]: [],
        }))
      }
      toast.success(t('Saved successfully'))
      setPending(null)
    } catch (error) {
      handleServerError(error, t('Operation failed'))
    }
  }

  const limit = pendingLimit(pending)

  const switchMode = async () => {
    if (!modeTarget) return
    const currentMode =
      modeTarget.scope === 'team'
        ? modeTarget.team.allocation_mode
        : modeTarget.member.allocation_mode
    const nextMode: AllocationMode =
      currentMode === 'inherit' ? 'fixed' : 'inherit'
    setModeBusy(true)
    try {
      if (modeTarget.scope === 'team') {
        requireServerSuccess(
          await setTeamAllocationMode(modeTarget.team.id, nextMode)
        )
      } else if (modeTarget.scope === 'member') {
        requireServerSuccess(
          await setMemberAllocationMode(
            modeTarget.team.id,
            modeTarget.member.id,
            nextMode
          )
        )
      } else {
        requireServerSuccess(
          await setDepartmentMemberAllocationMode(
            modeTarget.department.id,
            modeTarget.member.id,
            nextMode
          )
        )
      }
      await queryClient.invalidateQueries({ queryKey: QUOTA_OVERVIEW_KEY })
      toast.success(t('Saved successfully'))
      setModeTarget(null)
    } catch (error) {
      handleServerError(error, t('Operation failed'))
    } finally {
      setModeBusy(false)
    }
  }

  let modeTitle = ''
  let modeDescription = ''
  if (modeTarget?.scope === 'team') {
    const inheriting = modeTarget.team.allocation_mode === 'inherit'
    modeTitle = inheriting
      ? t('Switch This Team to Fixed Allocation')
      : t('Switch This Team to Inherited Quota')
    if (inheriting) {
      modeDescription = t(
        'The team no longer inherits from the department. Allocate quota to it before granting member quota.'
      )
    } else {
      const release =
        modeTarget.team.quota_allocated - modeTarget.team.quota_granted
      modeDescription =
        release > 0
          ? t(
              'Unallocated quota ({{quota}}) returns to the department. Quota already granted or consumed stays in the team.',
              { quota: formatQuota(release) }
            )
          : t('Quota already granted or consumed stays in the team.')
    }
  } else if (modeTarget) {
    const inheriting = modeTarget.member.allocation_mode === 'inherit'
    const departmentMember = modeTarget.scope === 'department-member'
    modeTitle = inheriting
      ? t('Switch This Member to Fixed Allocation')
      : t('Switch This Member to Inherited Quota')
    if (inheriting) {
      modeDescription = t(
        "The member's wallet is no longer bypassed. Grant quota to the member before they make requests."
      )
    } else if (modeTarget.member.quota > 0) {
      modeDescription = departmentMember
        ? t(
            'Unused granted quota ({{quota}}) returns to the department; the member then draws from the department pool. Keys become unlimited by default.',
            { quota: formatQuota(modeTarget.member.quota) }
          )
        : t(
            'Unused granted quota ({{quota}}) returns to the team; the member then draws from the shared pool. Keys become unlimited by default.',
            { quota: formatQuota(modeTarget.member.quota) }
          )
    } else {
      modeDescription = departmentMember
        ? t(
            'The member then draws from the department pool. Keys become unlimited by default.'
          )
        : t(
            'The member then draws from the shared pool. Keys become unlimited by default.'
          )
    }
  }

  let emptyContent: ReactNode = null
  if (isLoading) {
    emptyContent = (
      <p className='text-muted-foreground text-sm'>{t('Loading...')}</p>
    )
  } else if (departments.length === 0) {
    emptyContent = (
      <p className='text-muted-foreground text-sm'>
        {t('No quota data available')}
      </p>
    )
  }

  return (
    <>
      <SectionPageLayout>
        <SectionPageLayout.Title>
          {t('Quota Allocation')}
        </SectionPageLayout.Title>
        <SectionPageLayout.Content>
          {emptyContent ?? (
            <div className='space-y-3'>
              {departments.map((department) => (
              <div key={department.id} className='space-y-3 rounded-lg border p-3'>
                <div className='flex flex-wrap items-center justify-between gap-2'>
                  <div>
                    <p className='text-sm font-medium'>{department.name}</p>
                    {department.quota_visible ? (
                      <p className='text-muted-foreground text-xs'>
                        {t('Budget')}: {formatQuota(department.quota_budget)} ·{' '}
                        {t('Used')}: {formatQuota(department.quota_used)} ·{' '}
                        {t('Remaining')}:{' '}
                        {formatQuota(department.quota_remaining)}
                      </p>
                    ) : null}
                  </div>
                  {department.can_set_budget ? (
                    <Button
                      variant='outline'
                      size='sm'
                      onClick={() => setPending({ kind: 'budget', department })}
                    >
                      {t('Set Budget')}
                    </Button>
                  ) : null}
                </div>

                {department.teams.map((team) => (
                  <div
                    key={team.id}
                    className='bg-muted/40 space-y-2 rounded-md p-2'
                  >
                    <div className='flex flex-wrap items-center justify-between gap-2'>
                      <p className='text-sm'>
                        {team.name}
                        <span className='text-muted-foreground ml-2 text-xs'>
                          {team.allocation_mode === 'inherit' ? (
                            <>
                              {t('Inherited')} · {t('Remaining')}:{' '}
                              {formatQuota(team.quota_remaining)}
                            </>
                          ) : (
                            <>
                              {t('Allocated')}:{' '}
                              {formatQuota(team.quota_allocated)} ·{' '}
                              {t('Granted')}:{' '}
                              {formatQuota(team.quota_granted)} · {t('Used')}:{' '}
                              {formatQuota(team.quota_used)} · {t('Remaining')}:{' '}
                              {formatQuota(team.quota_remaining)}
                            </>
                          )}
                        </span>
                      </p>
                      {department.can_manage_teams ? (
                        <div className='flex gap-2'>
                          {team.allocation_mode !== 'inherit' ? (
                            <>
                              <Button
                                variant='outline'
                                size='sm'
                                onClick={() =>
                                  setPending({
                                    kind: 'allocate',
                                    department,
                                    team,
                                  })
                                }
                              >
                                {t('Allocate')}
                              </Button>
                              <Button
                                variant='outline'
                                size='sm'
                                disabled={team.quota_remaining <= 0}
                                onClick={() =>
                                  setPending({
                                    kind: 'revoke-team',
                                    department,
                                    team,
                                  })
                                }
                              >
                                {t('Revoke')}
                              </Button>
                            </>
                          ) : null}
                          <Button
                            variant='outline'
                            size='sm'
                            onClick={() => setModeTarget({ scope: 'team', team })}
                          >
                            {team.allocation_mode === 'inherit'
                              ? t('Switch to Fixed')
                              : t('Switch to Inherited')}
                          </Button>
                        </div>
                      ) : null}
                    </div>

                    <QuotaMemberList
                      members={team.members}
                      canManage={team.can_manage_members}
                      poolRemaining={team.quota_remaining}
                      selectedIds={selection[team.id] ?? []}
                      onToggleMember={(memberId, checked) =>
                        toggleMemberSelection(team.id, memberId, checked)
                      }
                      onToggleAll={(memberIds, checked) =>
                        toggleTeamSelection(team.id, memberIds, checked)
                      }
                      onGrant={(member) =>
                        setPending({ kind: 'grant', department, team, member })
                      }
                      onRevoke={(member) =>
                        setPending({
                          kind: 'revoke-member',
                          department,
                          team,
                          member,
                        })
                      }
                      onSwitchMode={(member) =>
                        setModeTarget({ scope: 'member', team, member })
                      }
                      onGrantSelected={(members) =>
                        setPending({
                          kind: 'grant-batch',
                          department,
                          team,
                          members,
                        })
                      }
                      onRevokeSelected={(members) =>
                        setPending({
                          kind: 'revoke-batch',
                          department,
                          team,
                          members,
                        })
                      }
                    />
                  </div>
                ))}
                {department.unassigned_members.length > 0 ? (
                  <div className='bg-muted/40 space-y-2 rounded-md p-2'>
                    <div className='flex flex-wrap items-center justify-between gap-2'>
                      <p className='text-sm'>
                        {t('Not in a team')}
                        <span className='text-muted-foreground ml-2 text-xs'>
                          {t('Remaining')}:{' '}
                          {formatQuota(department.quota_remaining)}
                        </span>
                      </p>
                    </div>
                    <QuotaMemberList
                      members={department.unassigned_members}
                      canManage={department.can_manage_unassigned}
                      poolRemaining={department.quota_remaining}
                      selectedIds={selection[-department.id] ?? []}
                      onToggleMember={(memberId, checked) =>
                        toggleMemberSelection(-department.id, memberId, checked)
                      }
                      onToggleAll={(memberIds, checked) =>
                        toggleTeamSelection(-department.id, memberIds, checked)
                      }
                      onGrant={(member) =>
                        setPending({
                          kind: 'grant-department-member',
                          department,
                          member,
                        })
                      }
                      onRevoke={(member) =>
                        setPending({
                          kind: 'revoke-department-member',
                          department,
                          member,
                        })
                      }
                      onSwitchMode={(member) =>
                        setModeTarget({
                          scope: 'department-member',
                          department,
                          member,
                        })
                      }
                      onGrantSelected={(members) =>
                        setPending({
                          kind: 'grant-department-batch',
                          department,
                          members,
                        })
                      }
                      onRevokeSelected={(members) =>
                        setPending({
                          kind: 'revoke-department-batch',
                          department,
                          members,
                        })
                      }
                    />
                  </div>
                ) : null}
              </div>
            ))}
          </div>
        )}
        </SectionPageLayout.Content>
      </SectionPageLayout>
      <QuotaAmountDialog
        pending={pending}
        limit={limit}
        revoke={
          pending?.kind === 'revoke-team' ||
          pending?.kind === 'revoke-member' ||
          pending?.kind === 'revoke-batch' ||
          pending?.kind === 'revoke-department-member' ||
          pending?.kind === 'revoke-department-batch'
        }
        title={pendingTitle(pending, t)}
        onOpenChange={(open) => {
          if (!open) setPending(null)
        }}
        onSubmit={submit}
      />
      <ConfirmDialog
        open={modeTarget !== null}
        onOpenChange={(open) => {
          if (!open && !modeBusy) setModeTarget(null)
        }}
        title={modeTitle}
        desc={modeDescription}
        isLoading={modeBusy}
        handleConfirm={() => void switchMode()}
      />
    </>
  )
}

function pendingLimit(pending: PendingAction | null): number | undefined {
  if (!pending) return undefined
  if (pending.kind === 'allocate') return pending.department.quota_remaining
  if (pending.kind === 'grant') return pending.team.quota_remaining
  if (pending.kind === 'revoke-team') return pending.team.quota_remaining
  if (pending.kind === 'revoke-member') return pending.member.quota
  if (pending.kind === 'grant-batch') {
    return Math.floor(pending.team.quota_remaining / pending.members.length)
  }
  if (pending.kind === 'revoke-batch') {
    return Math.min(...pending.members.map((member) => member.quota))
  }
  if (pending.kind === 'grant-department-member') {
    return pending.department.quota_remaining
  }
  if (pending.kind === 'revoke-department-member') return pending.member.quota
  if (pending.kind === 'grant-department-batch') {
    return Math.floor(
      pending.department.quota_remaining / pending.members.length
    )
  }
  if (pending.kind === 'revoke-department-batch') {
    return Math.min(...pending.members.map((member) => member.quota))
  }
  return undefined
}

function pendingTitle(
  pending: PendingAction | null,
  t: (key: string) => string
): string {
  if (!pending) return ''
  if (pending.kind === 'budget') return t('Set Department Budget')
  if (pending.kind === 'allocate') return t('Allocate Quota to Team')
  if (pending.kind === 'grant') return t('Grant Quota to Member')
  if (pending.kind === 'revoke-team') return t('Revoke Quota from Team')
  if (pending.kind === 'grant-batch') return t('Grant Quota to Selected Members')
  if (pending.kind === 'revoke-batch') {
    return t('Revoke Quota from Selected Members')
  }
  if (pending.kind === 'grant-department-member') {
    return t('Grant Quota to Member')
  }
  if (pending.kind === 'revoke-department-member') {
    return t('Revoke Quota from Member')
  }
  if (pending.kind === 'grant-department-batch') {
    return t('Grant Quota to Selected Members')
  }
  if (pending.kind === 'revoke-department-batch') {
    return t('Revoke Quota from Selected Members')
  }
  return t('Revoke Quota from Member')
}

interface QuotaAmountDialogProps {
  pending: PendingAction | null
  limit?: number
  revoke: boolean
  title: string
  onOpenChange: (open: boolean) => void
  onSubmit: (amount: number, all: boolean) => Promise<void>
}

function QuotaAmountDialog(props: QuotaAmountDialogProps) {
  const { t } = useTranslation()
  const [amount, setAmount] = useState('')
  const [busy, setBusy] = useState(false)
  // Currency input is limited to cents, while quota is an arbitrary integer.
  // The unit toggle and the "all" request let an operator reach the exact value.
  const [unitMode, setUnitMode] = useState(false)
  const [allRequest, setAllRequest] = useState(false)

  useEffect(() => {
    setAmount('')
    setUnitMode(false)
    setAllRequest(false)
  }, [props.pending])

  if (!props.pending) return null

  const isBudget = props.pending.kind === 'budget'
  const isBatch =
    props.pending.kind === 'grant-batch' ||
    props.pending.kind === 'revoke-batch' ||
    props.pending.kind === 'grant-department-batch' ||
    props.pending.kind === 'revoke-department-batch'
  let description = t('Set the total budget of this department')
  if (
    props.pending.kind === 'grant-batch' ||
    props.pending.kind === 'grant-department-batch'
  ) {
    description = t(
      'Granted to each of {{count}} selected members. Per-member limit: {{quota}}',
      {
        count: props.pending.members.length,
        quota: formatQuota(props.limit ?? 0),
      }
    )
  } else if (
    props.pending.kind === 'revoke-batch' ||
    props.pending.kind === 'revoke-department-batch'
  ) {
    description = t(
      'Revoked from each of {{count}} selected members. Per-member limit: {{quota}}',
      {
        count: props.pending.members.length,
        quota: formatQuota(props.limit ?? 0),
      }
    )
  } else if (props.revoke) {
    description = t('Available to revoke: {{quota}}', {
      quota: formatQuota(props.limit ?? 0),
    })
  } else if (props.limit !== undefined) {
    description = t('Available to allocate: {{quota}}', {
      quota: formatQuota(props.limit),
    })
  }

  const submit = async () => {
    if (allRequest) {
      setBusy(true)
      try {
        await props.onSubmit(0, true)
      } finally {
        setBusy(false)
      }
      return
    }
    const value = Number.parseFloat(amount)
    if (!Number.isFinite(value) || value <= 0) return
    const quota = unitMode ? Math.round(value) : parseQuotaFromDollars(value)
    if (!Number.isFinite(quota) || quota <= 0) return
    setBusy(true)
    try {
      await props.onSubmit(quota, false)
    } finally {
      setBusy(false)
    }
  }

  const typed = Number.parseFloat(amount)
  let convertedQuota = 0
  if (allRequest) {
    convertedQuota = props.limit ?? 0
  } else if (Number.isFinite(typed) && typed > 0) {
    convertedQuota = unitMode ? Math.round(typed) : parseQuotaFromDollars(typed)
  }
  const tinyRemainder =
    props.limit !== undefined &&
    props.limit > 0 &&
    quotaUnitsToEditableAmount(props.limit) < 0.01

  let allButton: ReactNode = null
  if (isBudget) {
    allButton = (
      <Button
        variant='outline'
        onClick={() => {
          setAmount('')
          setAllRequest(true)
        }}
      >
        {t('Clear remaining')}
      </Button>
    )
  } else if (props.limit !== undefined && props.limit > 0 && !isBatch) {
    const limitAmount = unitMode
      ? props.limit
      : quotaUnitsToEditableAmount(props.limit)
    allButton = (
      <Button
        variant='outline'
        onClick={() => {
          setAmount(String(limitAmount))
          setAllRequest(true)
        }}
      >
        {t('All')}
      </Button>
    )
  }

  return (
    <Dialog
      open
      onOpenChange={props.onOpenChange}
      title={props.title}
      description={description}
      contentHeight='auto'
      footer={
        <>
          <Button variant='outline' onClick={() => props.onOpenChange(false)}>
            {t('Cancel')}
          </Button>
          <Button disabled={busy} onClick={submit}>
            {t('Confirm')}
          </Button>
        </>
      }
    >
      <div className='space-y-2'>
        <p className='text-sm font-medium'>
          {unitMode
            ? t('Amount (quota)')
            : t('Amount ({{currency}})', { currency: getCurrencyLabel() })}
        </p>
        <div className='flex flex-wrap gap-2'>
          <Input
            type='number'
            min={0}
            step={unitMode ? 1 : getEditableQuotaStep()}
            value={allRequest ? '' : amount}
            disabled={allRequest}
            placeholder={allRequest ? t('All remaining quota will be used') : ''}
            onChange={(event) => {
              setAmount(event.target.value)
              setAllRequest(false)
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter') void submit()
            }}
          />
          {allButton}
          <Button
            variant='ghost'
            onClick={() => {
              setAmount('')
              setAllRequest(false)
              setUnitMode((current) => !current)
            }}
          >
            {unitMode ? t('Enter in currency') : t('Enter in quota units')}
          </Button>
        </div>
        {allRequest ? (
          <p className='text-muted-foreground text-xs'>
            {t('All remaining quota will be used')}
          </p>
        ) : (
          <>
            <p className='text-muted-foreground text-xs'>
              {t('Converted: {{quota}}', {
                quota: formatQuota(convertedQuota),
              })}
            </p>
            <p className='text-muted-foreground text-xs'>
              {t('Quota units: {{quota}}', {
                quota: convertedQuota.toLocaleString(),
              })}
            </p>
          </>
        )}
        {tinyRemainder ? (
          <p className='text-muted-foreground text-xs'>
            {t('Less than {{amount}} remains', {
              amount: `${getCurrencyLabel()}0.01`,
            })}
          </p>
        ) : null}
      </div>
    </Dialog>
  )
}
