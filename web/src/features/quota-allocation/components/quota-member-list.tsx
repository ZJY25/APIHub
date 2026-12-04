import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { formatQuota } from '@/lib/format'

import type { QuotaMember } from '../types'

interface QuotaMemberListProps {
  members: QuotaMember[]
  canManage: boolean
  /** Remaining quota of the pool this list draws from. */
  poolRemaining: number
  selectedIds: string[]
  onToggleMember: (memberId: string, checked: boolean) => void
  onToggleAll: (memberIds: string[], checked: boolean) => void
  onGrant: (member: QuotaMember) => void
  onRevoke: (member: QuotaMember) => void
  onSwitchMode: (member: QuotaMember) => void
  onGrantSelected: (members: QuotaMember[]) => void
  onRevokeSelected: (members: QuotaMember[]) => void
}

/**
 * Renders the member rows of one pool, including the batch toolbar and the
 * per-member grant, revoke and allocation-mode actions. Teams and team-less
 * department members share the same behavior, so both use this list.
 */
export function QuotaMemberList(props: QuotaMemberListProps) {
  const { t } = useTranslation()
  const selectable = props.members.filter(
    (member) => member.allocation_mode !== 'inherit'
  )
  const selected = selectable.filter((member) =>
    props.selectedIds.includes(member.id)
  )

  if (props.members.length === 0) {
    return (
      <p className='text-muted-foreground text-xs'>{t('No members yet')}</p>
    )
  }

  return (
    <div className='space-y-2'>
      {props.canManage && selectable.length > 0 ? (
        <div className='flex flex-wrap items-center gap-2 text-xs'>
          <label className='flex items-center gap-2'>
            <Checkbox
              checked={
                selected.length > 0 && selected.length === selectable.length
              }
              onCheckedChange={(checked) =>
                props.onToggleAll(
                  selectable.map((member) => member.id),
                  checked === true
                )
              }
            />
            {t('Select all')}
          </label>
          <Button
            variant='outline'
            size='sm'
            disabled={
              selected.length === 0 ||
              Math.floor(props.poolRemaining / Math.max(selected.length, 1)) <= 0
            }
            onClick={() => props.onGrantSelected(selected)}
          >
            {t('Grant Selected')}
          </Button>
          <Button
            variant='outline'
            size='sm'
            disabled={
              selected.length === 0 ||
              Math.min(...selected.map((member) => member.quota)) <= 0
            }
            onClick={() => props.onRevokeSelected(selected)}
          >
            {t('Revoke Selected')}
          </Button>
        </div>
      ) : null}

      <div className='space-y-1'>
        {props.members.map((member) => (
          <div
            key={member.id}
            className='flex flex-wrap items-center justify-between gap-2 text-xs'
          >
            <div className='flex items-center gap-2'>
              {props.canManage && member.allocation_mode !== 'inherit' ? (
                <Checkbox
                  checked={props.selectedIds.includes(member.id)}
                  onCheckedChange={(checked) =>
                    props.onToggleMember(member.id, checked === true)
                  }
                  aria-label={t('Select {{name}}', { name: member.username })}
                />
              ) : null}
              <span>
                {member.username}
                {member.allocation_mode === 'inherit' ? (
                  <span className='text-muted-foreground ml-2'>
                    {t('Unlimited')} · {formatQuota(member.pool_available)}
                    {member.pool_name
                      ? ` (${t('Inherited from {{name}}', {
                          name: member.pool_name,
                        })})`
                      : ''}
                  </span>
                ) : (
                  <span className='text-muted-foreground ml-2'>
                    {formatQuota(member.quota)}
                  </span>
                )}
              </span>
            </div>
            {props.canManage ? (
              <div className='flex gap-1'>
                {member.allocation_mode !== 'inherit' ? (
                  <>
                    <Button
                      variant='ghost'
                      size='sm'
                      onClick={() => props.onGrant(member)}
                    >
                      {t('Grant')}
                    </Button>
                    <Button
                      variant='ghost'
                      size='sm'
                      disabled={member.quota <= 0}
                      onClick={() => props.onRevoke(member)}
                    >
                      {t('Revoke')}
                    </Button>
                  </>
                ) : null}
                <Button
                  variant='ghost'
                  size='sm'
                  onClick={() => props.onSwitchMode(member)}
                >
                  {member.allocation_mode === 'inherit'
                    ? t('Switch to Fixed')
                    : t('Switch to Inherited')}
                </Button>
              </div>
            ) : null}
          </div>
        ))}
      </div>
    </div>
  )
}
