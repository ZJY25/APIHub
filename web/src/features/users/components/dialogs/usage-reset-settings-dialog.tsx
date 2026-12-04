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
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
import { Switch } from '@/components/ui/switch'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import {
  getUsageResetSettings,
  resetAllUserUsage,
  updateUsageResetSettings,
} from '../../api'

const DEFAULT_INTERVAL_HOURS = 720
const MIN_INTERVAL_HOURS = 1
const MAX_INTERVAL_HOURS = 24 * 365

interface Props {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Called after a successful immediate reset of every user. */
  onResetAllSuccess?: () => void
}

export function UsageResetSettingsDialog(props: Props) {
  const { t } = useTranslation()
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [resetting, setResetting] = useState(false)
  const [confirmResetAll, setConfirmResetAll] = useState(false)
  const [enabled, setEnabled] = useState(false)
  const [intervalHours, setIntervalHours] = useState(
    String(DEFAULT_INTERVAL_HOURS)
  )

  useEffect(() => {
    if (!props.open) return
    let cancelled = false
    setLoading(true)
    setConfirmResetAll(false)
    const load = async () => {
      try {
        const settings = await getUsageResetSettings()
        if (cancelled) return
        setEnabled(settings.enabled)
        setIntervalHours(String(settings.intervalHours))
      } catch (error) {
        handleServerError(error, t('Failed to load usage reset settings'))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    return () => {
      cancelled = true
    }
  }, [props.open, t])

  const parsedInterval = Number.parseInt(intervalHours, 10)
  const intervalValid =
    Number.isFinite(parsedInterval) &&
    parsedInterval >= MIN_INTERVAL_HOURS &&
    parsedInterval <= MAX_INTERVAL_HOURS

  const handleSave = async () => {
    if (!intervalValid) return
    setSaving(true)
    try {
      await updateUsageResetSettings(enabled, parsedInterval)
      toast.success(t('Saved successfully'))
      props.onOpenChange(false)
    } catch (error) {
      handleServerError(error, t('Save failed'))
    } finally {
      setSaving(false)
    }
  }

  const handleResetAll = async () => {
    setResetting(true)
    try {
      const result = await resetAllUserUsage()
      requireServerSuccess(result)
      toast.success(t('Usage reset successfully'))
      props.onResetAllSuccess?.()
      props.onOpenChange(false)
    } catch (error) {
      handleServerError(error, t('Failed to reset usage'))
    } finally {
      setResetting(false)
    }
  }

  return (
    <Dialog
      open={props.open}
      onOpenChange={props.onOpenChange}
      title={t('Usage Reset')}
      description={t(
        'Clear accumulated usage without deleting usage logs. Users can still review their history.'
      )}
      contentHeight='auto'
      bodyClassName='space-y-4'
      footer={
        <>
          <Button
            variant='outline'
            onClick={() => props.onOpenChange(false)}
            disabled={saving}
          >
            {t('Cancel')}
          </Button>
          <Button
            onClick={handleSave}
            disabled={loading || saving || !intervalValid}
          >
            {saving ? t('Saving...') : t('Save')}
          </Button>
        </>
      }
    >
      <div className='flex items-center justify-between gap-4'>
        <div className='space-y-1'>
          <p className='text-sm font-medium'>
            {t('Enable scheduled usage reset')}
          </p>
          <p className='text-muted-foreground text-xs'>
            {t('Periodically clear accumulated usage on a global schedule.')}
          </p>
        </div>
        <Switch
          checked={enabled}
          onCheckedChange={setEnabled}
          disabled={loading}
        />
      </div>

      <div className='space-y-2'>
        <p className='text-sm font-medium'>{t('Reset interval (hours)')}</p>
        <Input
          type='number'
          min={MIN_INTERVAL_HOURS}
          max={MAX_INTERVAL_HOURS}
          value={intervalHours}
          onChange={(event) => setIntervalHours(event.target.value)}
          disabled={loading || !enabled}
        />
        <p
          className={
            intervalValid
              ? 'text-muted-foreground text-xs'
              : 'text-destructive text-xs'
          }
        >
          {intervalValid
            ? t('Between {{min}} and {{max}} hours (720 hours by default).', {
                min: MIN_INTERVAL_HOURS,
                max: MAX_INTERVAL_HOURS,
              })
            : t('Reset interval must be between {{min}} and {{max}} hours.', {
                min: MIN_INTERVAL_HOURS,
                max: MAX_INTERVAL_HOURS,
              })}
        </p>
      </div>

      <Separator />

      <div className='space-y-2'>
        <p className='text-sm font-medium'>{t('Reset all users now')}</p>
        <p className='text-muted-foreground text-xs'>
          {t(
            'Immediately clear accumulated usage for every user. Usage logs are kept.'
          )}
        </p>
        {confirmResetAll ? (
          <div className='flex gap-2'>
            <Button
              variant='destructive'
              size='sm'
              onClick={handleResetAll}
              disabled={resetting}
            >
              {resetting ? t('Resetting...') : t('Confirm reset all')}
            </Button>
            <Button
              variant='outline'
              size='sm'
              onClick={() => setConfirmResetAll(false)}
              disabled={resetting}
            >
              {t('Cancel')}
            </Button>
          </div>
        ) : (
          <Button
            variant='outline'
            size='sm'
            onClick={() => setConfirmResetAll(true)}
            disabled={loading}
          >
            {t('Reset all users now')}
          </Button>
        )}
      </div>
    </Dialog>
  )
}
