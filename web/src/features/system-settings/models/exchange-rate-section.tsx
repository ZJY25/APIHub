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
import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import dayjs from 'dayjs'
import type { Resolver } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import * as z from 'zod'

import { Button } from '@/components/ui/button'
import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { handleServerError } from '@/lib/handle-server-error'
import { requireServerSuccess } from '@/lib/server-error-message'

import { syncExchangeRate } from '../api'
import {
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useSettingsForm } from '../hooks/use-settings-form'
import { useUpdateOption } from '../hooks/use-update-option'
import { safeNumberFieldProps } from '../utils/numeric-field'

type ExchangeRateDefaults = {
  USDExchangeRate: number
  'exchange_rate_setting.auto_sync_enabled': boolean
  'exchange_rate_setting.last_sync_at': number
}

const createExchangeRateSchema = (t: (key: string) => string) =>
  z.object({
    USDExchangeRate: z.coerce
      .number()
      .gt(0, t('Exchange rate must be greater than 0')),
    exchange_rate_setting: z.object({
      auto_sync_enabled: z.boolean(),
    }),
  })

type ExchangeRateFormValues = z.infer<
  ReturnType<typeof createExchangeRateSchema>
>

export function ExchangeRateSection(props: {
  defaultValues: ExchangeRateDefaults
}) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const queryClient = useQueryClient()
  const exchangeRateSchema = createExchangeRateSchema(t)

  const { form, handleSubmit, handleReset, isDirty, isSubmitting } =
    useSettingsForm<ExchangeRateFormValues>({
      resolver: zodResolver(exchangeRateSchema) as Resolver<
        ExchangeRateFormValues,
        unknown,
        ExchangeRateFormValues
      >,
      defaultValues: {
        USDExchangeRate: props.defaultValues.USDExchangeRate,
        exchange_rate_setting: {
          auto_sync_enabled:
            props.defaultValues['exchange_rate_setting.auto_sync_enabled'],
        },
      },
      onSubmit: async (_data, changedFields) => {
        for (const [key, value] of Object.entries(changedFields)) {
          if (typeof value === 'number' || typeof value === 'boolean') {
            await updateOption.mutateAsync({ key, value })
          }
        }
      },
    })

  const syncRate = useMutation({
    mutationFn: async () => requireServerSuccess(await syncExchangeRate()),
    meta: { errorToast: false },
    onSuccess: (result) => {
      const rate = result.data?.usd_exchange_rate
      if (typeof rate !== 'number') {
        handleServerError(result, t('Failed to fetch the exchange rate'))
        return
      }
      form.setValue('USDExchangeRate', rate, { shouldDirty: false })
      toast.success(t('Setting updated successfully'))
      void queryClient.invalidateQueries({ queryKey: ['system-options'] })
      void queryClient.invalidateQueries({ queryKey: ['status'] })
      try {
        window.localStorage.removeItem('status')
      } catch {
        /* Storage can be unavailable in private mode. */
      }
    },
    onError: (error) =>
      handleServerError(error, t('Failed to fetch the exchange rate')),
  })

  const lastSyncAt = props.defaultValues['exchange_rate_setting.last_sync_at']
  const lastSyncLabel =
    lastSyncAt > 0
      ? `${t('Last updated')}: ${dayjs.unix(lastSyncAt).format('YYYY-MM-DD HH:mm')}`
      : t('Never')

  return (
    <SettingsSection title={t('Pricing & Display')}>
      <Form {...form}>
        <SettingsForm onSubmit={handleSubmit}>
          <SettingsPageFormActions
            onSave={handleSubmit}
            onReset={handleReset}
            isSaving={updateOption.isPending || isSubmitting}
            isResetDisabled={!isDirty}
          />

          <FormField
            control={form.control}
            name='USDExchangeRate'
            render={({ field }) => (
              <FormItem className='max-w-md'>
                <FormLabel>{t('USD Exchange Rate')}</FormLabel>
                <FormControl>
                  <Input
                    type='number'
                    step='0.0001'
                    min='0.0001'
                    {...safeNumberFieldProps(field)}
                  />
                </FormControl>
                <FormDescription>
                  {t(
                    'Changing this rate only affects display conversion. Recharge prices are unchanged.'
                  )}
                </FormDescription>
                <div className='flex flex-wrap items-center gap-2'>
                  <Button
                    type='button'
                    size='sm'
                    variant='outline'
                    disabled={syncRate.isPending}
                    onClick={() => syncRate.mutate()}
                  >
                    {syncRate.isPending ? t('Loading...') : t('Refresh')}
                  </Button>
                  <span className='text-muted-foreground text-xs'>
                    {lastSyncLabel}
                  </span>
                </div>
                <FormMessage />
              </FormItem>
            )}
          />

          <FormField
            control={form.control}
            name='exchange_rate_setting.auto_sync_enabled'
            render={({ field }) => (
              <SettingsSwitchItem>
                <SettingsSwitchContent>
                  <FormLabel>{t('Daily auto sync')}</FormLabel>
                  <FormDescription>
                    {t(
                      'Refresh the exchange rate once a day from Frankfurter.'
                    )}
                  </FormDescription>
                </SettingsSwitchContent>
                <FormControl>
                  <Switch
                    checked={field.value}
                    onCheckedChange={field.onChange}
                  />
                </FormControl>
              </SettingsSwitchItem>
            )}
          />
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
