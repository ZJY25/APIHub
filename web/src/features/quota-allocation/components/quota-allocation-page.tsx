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
  grantMemberQuota,
  revokeMemberQuota,
  revokeTeamQuota,
  setDepartmentBudget,
} from '../api'
import type { QuotaDepartment, QuotaMember, QuotaTeam } from '../types'

type PendingAction =
  | { kind: 'budget'; department: QuotaDepartment }
  | { kind: 'allocate'; department: QuotaDepartment; team: QuotaTeam }
  | { kind: 'grant'; department: QuotaDepartment; team: QuotaTeam; member: QuotaMember }
  | { kind: 'revoke-team'; department: QuotaDepartment; team: QuotaTeam }
  | { kind: 'revoke-member'; department: QuotaDepartment; team: QuotaTeam; member: QuotaMember }

const QUOTA_OVERVIEW_KEY = ['quota-allocation']

export function QuotaAllocationPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { data: departments = [], isLoading } = useQuery({
    queryKey: QUOTA_OVERVIEW_KEY,
    queryFn: getQuotaOverview,
  })
  const [pending, setPending] = useState<PendingAction | null>(null)

  const submit = async (amount: number) => {
    if (!pending || amount <= 0) return
    try {
      if (pending.kind === 'budget') {
        requireServerSuccess(
          await setDepartmentBudget(pending.department.id, amount)
        )
      } else if (pending.kind === 'allocate') {
        requireServerSuccess(await allocateTeamQuota(pending.team.id, amount))
      } else if (pending.kind === 'grant') {
        requireServerSuccess(
          await grantMemberQuota(pending.team.id, pending.member.id, amount)
        )
      } else if (pending.kind === 'revoke-team') {
        requireServerSuccess(await revokeTeamQuota(pending.team.id, amount))
      } else if (pending.kind === 'revoke-member') {
        requireServerSuccess(
          await revokeMemberQuota(pending.team.id, pending.member.id, amount)
        )
      }
      await queryClient.invalidateQueries({ queryKey: QUOTA_OVERVIEW_KEY })
      toast.success(t('Saved successfully'))
      setPending(null)
    } catch (error) {
      handleServerError(error, t('Operation failed'))
    }
  }

  const limit = pendingLimit(pending)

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
                          {t('Allocated')}:{' '}
                          {formatQuota(team.quota_allocated)} ·{' '}
                          {t('Remaining')}: {formatQuota(team.quota_remaining)}
                        </span>
                      </p>
                      {department.can_manage_teams ? (
                        <div className='flex gap-2'>
                          <Button
                            variant='outline'
                            size='sm'
                            onClick={() =>
                              setPending({ kind: 'allocate', department, team })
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
                        </div>
                      ) : null}
                    </div>

                    {team.members.length === 0 ? (
                      <p className='text-muted-foreground text-xs'>
                        {t('No members yet')}
                      </p>
                    ) : (
                      <div className='space-y-1'>
                        {team.members.map((member) => (
                          <div
                            key={member.id}
                            className='flex flex-wrap items-center justify-between gap-2 text-xs'
                          >
                            <span>
                              {member.username}
                              <span className='text-muted-foreground ml-2'>
                                {formatQuota(member.quota)}
                              </span>
                            </span>
                            {team.can_manage_members ? (
                              <div className='flex gap-1'>
                                <Button
                                  variant='ghost'
                                  size='sm'
                                  onClick={() =>
                                    setPending({
                                      kind: 'grant',
                                      department,
                                      team,
                                      member,
                                    })
                                  }
                                >
                                  {t('Grant')}
                                </Button>
                                <Button
                                  variant='ghost'
                                  size='sm'
                                  disabled={member.quota <= 0}
                                  onClick={() =>
                                    setPending({
                                      kind: 'revoke-member',
                                      department,
                                      team,
                                      member,
                                    })
                                  }
                                >
                                  {t('Revoke')}
                                </Button>
                              </div>
                            ) : null}
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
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
          pending?.kind === 'revoke-team' || pending?.kind === 'revoke-member'
        }
        title={pendingTitle(pending, t)}
        onOpenChange={(open) => {
          if (!open) setPending(null)
        }}
        onSubmit={submit}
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
  return t('Revoke Quota from Member')
}

interface QuotaAmountDialogProps {
  pending: PendingAction | null
  limit?: number
  revoke: boolean
  title: string
  onOpenChange: (open: boolean) => void
  onSubmit: (amount: number) => Promise<void>
}

function QuotaAmountDialog(props: QuotaAmountDialogProps) {
  const { t } = useTranslation()
  const [amount, setAmount] = useState('')
  const [busy, setBusy] = useState(false)
  // Currency input is limited to cents, while the remaining quota is an
  // arbitrary integer. Allocating the exact remainder needs its own path.
  const [useExactLimit, setUseExactLimit] = useState(false)

  useEffect(() => {
    setAmount('')
    setUseExactLimit(false)
  }, [props.pending])

  if (!props.pending) return null

  let description = t('Set the total budget of this department')
  if (props.revoke) {
    description = t('Available to revoke: {{quota}}', {
      quota: formatQuota(props.limit ?? 0),
    })
  } else if (props.limit !== undefined) {
    description = t('Available to allocate: {{quota}}', {
      quota: formatQuota(props.limit),
    })
  }

  const submit = async () => {
    const value = Number.parseFloat(amount)
    const quota =
      useExactLimit && props.limit !== undefined
        ? props.limit
        : parseQuotaFromDollars(value)
    if (!Number.isFinite(quota) || quota <= 0) return
    setBusy(true)
    try {
      await props.onSubmit(quota)
    } finally {
      setBusy(false)
    }
  }

  let convertedQuota = 0
  if (useExactLimit) {
    convertedQuota = props.limit ?? 0
  } else if (Number.parseFloat(amount) > 0) {
    convertedQuota = parseQuotaFromDollars(Number.parseFloat(amount))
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
          {t('Amount ({{currency}})', { currency: getCurrencyLabel() })}
        </p>
        <div className='flex gap-2'>
          <Input
            type='number'
            min={0}
            step={getEditableQuotaStep()}
            value={amount}
            onChange={(event) => {
              setAmount(event.target.value)
              setUseExactLimit(false)
            }}
            onKeyDown={(event) => {
              if (event.key === 'Enter') void submit()
            }}
          />
          {props.limit !== undefined && props.limit > 0 ? (
            <Button
              variant='outline'
              onClick={() => {
                setAmount(String(quotaUnitsToEditableAmount(props.limit ?? 0)))
                setUseExactLimit(true)
              }}
            >
              {t('All')}
            </Button>
          ) : null}
        </div>
        <p className='text-muted-foreground text-xs'>
          {t('Converted: {{quota}}', {
            quota: formatQuota(convertedQuota),
          })}
        </p>
      </div>
    </Dialog>
  )
}
