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
import { useMemo, useState } from 'react'
import { useForm, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Dialog } from '@/components/dialog'
import { PasswordInput } from '@/components/password-input'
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
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { Switch } from '@/components/ui/switch'
import { getCurrencyDisplay, getCurrencyLabel } from '@/lib/currency'
import {
  parseQuotaFromDollars,
  quotaUnitsToEditableAmount,
} from '@/lib/format'
import { handleServerError } from '@/lib/handle-server-error'
import { useAuthStore } from '@/stores/auth-store'

import { sendTestEmail } from '../api'

import {
  SettingsControlChildren,
  SettingsControlGroup,
  SettingsForm,
  SettingsSwitchContent,
  SettingsSwitchItem,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useResetForm } from '../hooks/use-reset-form'
import { useUpdateOption } from '../hooks/use-update-option'
import {
  createEmailSchema,
  parseResendSender,
  type EmailFormValues,
} from './email-settings-schema'

type EmailSettingsSectionProps = {
  defaultValues: Omit<EmailFormValues, 'ResendSenderName'>
}

type SmtpSecurityMode = 'none' | 'ssl_tls' | 'starttls'

function getSmtpSecurityMode(values: {
  SMTPSSLEnabled: boolean
  SMTPStartTLSEnabled: boolean
}): SmtpSecurityMode {
  if (values.SMTPSSLEnabled) return 'ssl_tls'
  if (values.SMTPStartTLSEnabled) return 'starttls'
  return 'none'
}

export function EmailSettingsSection({
  defaultValues,
}: EmailSettingsSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const emailSchema = createEmailSchema(t)
  const initialValues = useMemo(
    () => ({
      ...defaultValues,
      ...parseResendSender(defaultValues.ResendFrom),
      QuotaRemindThreshold: String(
        quotaUnitsToEditableAmount(
          Number(defaultValues.QuotaRemindThreshold) || 0
        )
      ),
    }),
    [defaultValues]
  )

  const form = useForm<EmailFormValues>({
    resolver: zodResolver(emailSchema),
    defaultValues: initialValues,
  })

  const [
    provider,
    smtpSSL,
    smtpStartTLS,
    quotaRemindEnabled,
    channelBalanceAlertEnabled,
  ] = useWatch({
    control: form.control,
    name: [
      'EmailProvider',
      'SMTPSSLEnabled',
      'SMTPStartTLSEnabled',
      'QuotaRemindEnabled',
      'ChannelBalanceAlertEnabled',
    ],
  })
  const tokensOnly = getCurrencyDisplay().meta.kind === 'tokens'
  const currentUser = useAuthStore((s) => s.auth.user)
  const [testEmailOpen, setTestEmailOpen] = useState(false)
  const [testEmail, setTestEmail] = useState('')
  const [testEmailType, setTestEmailType] = useState('test')
  const [sendingTestEmail, setSendingTestEmail] = useState(false)

  const openTestEmailDialog = (type: string) => {
    setTestEmailType(type)
    setTestEmail(currentUser?.email ?? '')
    setTestEmailOpen(true)
  }
  const testEmailTitle = t(
    {
      quota_alert: 'Send sample quota reminder',
      channel_alert: 'Send sample channel alert',
    }[testEmailType] ?? 'Send test email'
  )

  const handleSendTestEmail = async () => {
    const recipient = testEmail.trim()
    if (!recipient) {
      toast.error(t('Enter a recipient email address'))
      return
    }
    setSendingTestEmail(true)
    try {
      const response = await sendTestEmail(recipient, testEmailType)
      if (!response.success) {
        handleServerError(response, t('Failed to send test email'))
        return
      }
      toast.success(t('Test email sent successfully'))
      setTestEmailOpen(false)
    } catch (error) {
      handleServerError(error, t('Failed to send test email'))
    } finally {
      setSendingTestEmail(false)
    }
  }
  const isSaving = form.formState.isSubmitting || updateOption.isPending
  useResetForm(form, isSaving ? undefined : initialValues)

  const onSubmit = async (values: EmailFormValues) => {
    const securityMode = getSmtpSecurityMode(values)
    const sanitized = {
      SMTPServer: values.SMTPServer.trim(),
      SMTPPort: values.SMTPPort.trim(),
      SMTPAccount: values.SMTPAccount.trim(),
      SMTPFrom: values.SMTPFrom.trim(),
      SMTPToken: values.SMTPToken.trim(),
      SMTPSSLEnabled: securityMode === 'ssl_tls',
      SMTPStartTLSEnabled: securityMode === 'starttls',
      SMTPInsecureSkipVerify: values.SMTPInsecureSkipVerify,
      SMTPForceAuthLogin: values.SMTPForceAuthLogin,
    }

    const initial = {
      SMTPServer: defaultValues.SMTPServer.trim(),
      SMTPPort: defaultValues.SMTPPort.trim(),
      SMTPAccount: defaultValues.SMTPAccount.trim(),
      SMTPFrom: defaultValues.SMTPFrom.trim(),
      SMTPToken: defaultValues.SMTPToken.trim(),
      SMTPSSLEnabled: defaultValues.SMTPSSLEnabled,
      SMTPStartTLSEnabled: defaultValues.SMTPStartTLSEnabled,
      SMTPInsecureSkipVerify: defaultValues.SMTPInsecureSkipVerify,
      SMTPForceAuthLogin: defaultValues.SMTPForceAuthLogin,
    }

    const updates: Array<{ key: string; value: string | boolean }> = []

    if (values.EmailProvider === 'resend') {
      const from = values.ResendFrom.trim()
      const name = values.ResendSenderName.trim()
      if (
        from !== initialValues.ResendFrom ||
        name !== initialValues.ResendSenderName
      ) {
        // Quote display names so commas, quotes and angle brackets stay text,
        // not mailbox syntax. The server also validates the combined address.
        const escapedName = name.replaceAll('\\', '\\\\').replaceAll('"', '\\"')
        const sender = name ? `"${escapedName}" <${from}>` : from
        updates.push({ key: 'ResendFrom', value: sender })
      }
      const key = values.ResendApiKey.trim()
      if (key) updates.push({ key: 'ResendApiKey', value: key })
    } else {
      if (sanitized.SMTPServer !== initial.SMTPServer) {
        updates.push({ key: 'SMTPServer', value: sanitized.SMTPServer })
      }

      if (sanitized.SMTPPort !== initial.SMTPPort) {
        updates.push({ key: 'SMTPPort', value: sanitized.SMTPPort })
      }

      if (sanitized.SMTPAccount !== initial.SMTPAccount) {
        updates.push({ key: 'SMTPAccount', value: sanitized.SMTPAccount })
      }

      if (sanitized.SMTPFrom !== initial.SMTPFrom) {
        updates.push({ key: 'SMTPFrom', value: sanitized.SMTPFrom })
      }

      if (sanitized.SMTPToken && sanitized.SMTPToken !== initial.SMTPToken) {
        updates.push({ key: 'SMTPToken', value: sanitized.SMTPToken })
      }

      if (sanitized.SMTPSSLEnabled !== initial.SMTPSSLEnabled) {
        updates.push({
          key: 'SMTPSSLEnabled',
          value: sanitized.SMTPSSLEnabled,
        })
      }

      if (sanitized.SMTPStartTLSEnabled !== initial.SMTPStartTLSEnabled) {
        updates.push({
          key: 'SMTPStartTLSEnabled',
          value: sanitized.SMTPStartTLSEnabled,
        })
      }

      if (sanitized.SMTPInsecureSkipVerify !== initial.SMTPInsecureSkipVerify) {
        updates.push({
          key: 'SMTPInsecureSkipVerify',
          value: sanitized.SMTPInsecureSkipVerify,
        })
      }

      if (sanitized.SMTPForceAuthLogin !== initial.SMTPForceAuthLogin) {
        updates.push({
          key: 'SMTPForceAuthLogin',
          value: sanitized.SMTPForceAuthLogin,
        })
      }
    }

    if (values.QuotaRemindEnabled !== defaultValues.QuotaRemindEnabled) {
      updates.push({
        key: 'QuotaRemindEnabled',
        value: values.QuotaRemindEnabled,
      })
    }

    const threshold = values.QuotaRemindThreshold.trim()
    if (threshold !== initialValues.QuotaRemindThreshold) {
      updates.push({
        key: 'QuotaRemindThreshold',
        value: String(parseQuotaFromDollars(Number(threshold || 0))),
      })
    }

    if (
      values.QuotaRemindScanEnabled !== defaultValues.QuotaRemindScanEnabled
    ) {
      updates.push({
        key: 'QuotaRemindScanEnabled',
        value: values.QuotaRemindScanEnabled,
      })
    }
    if (
      values.ChannelBalanceAlertEnabled !==
      defaultValues.ChannelBalanceAlertEnabled
    ) {
      updates.push({
        key: 'ChannelBalanceAlertEnabled',
        value: values.ChannelBalanceAlertEnabled,
      })
    }
    const channelThreshold = values.ChannelBalanceAlertThreshold.trim()
    if (channelThreshold !== initialValues.ChannelBalanceAlertThreshold) {
      updates.push({
        key: 'ChannelBalanceAlertThreshold',
        value: String(Number(channelThreshold || 0)),
      })
    }
    const scanInterval = values.BalanceAlertScanIntervalHours.trim()
    if (scanInterval !== initialValues.BalanceAlertScanIntervalHours) {
      updates.push({
        key: 'BalanceAlertScanIntervalHours',
        value: scanInterval,
      })
    }

    // Save credentials first. A failed configuration write must not activate
    // the new provider; only the final selector write changes delivery.
    if (values.EmailProvider !== defaultValues.EmailProvider) {
      updates.push({ key: 'EmailProvider', value: values.EmailProvider })
    }

    try {
      for (const update of updates) {
        await updateOption.mutateAsync(update)
        if (update.key === 'ResendApiKey') {
          form.setValue('ResendKeyConfigured', true)
        }
      }
      form.setValue('ResendApiKey', '')
    } catch (error) {
      handleServerError(error)
    }
  }

  return (
    <SettingsSection title={t('Email & Notifications')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)} autoComplete='off'>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={isSaving}
          />
          <FormField
            control={form.control}
            name='EmailProvider'
            render={({ field }) => (
              <FormItem data-settings-form-span='full'>
                <FormLabel>{t('Email sending method')}</FormLabel>
                <FormControl>
                  <RadioGroup
                    value={field.value}
                    onValueChange={field.onChange}
                    disabled={isSaving}
                    className='grid-cols-1 gap-3 sm:grid-cols-2'
                  >
                    <Label
                      className='flex cursor-pointer items-center gap-3 rounded-lg border p-4'
                      htmlFor='email-provider-smtp'
                    >
                      <RadioGroupItem value='smtp' id='email-provider-smtp' />
                      SMTP
                    </Label>
                    <Label
                      className='flex cursor-pointer items-center gap-3 rounded-lg border p-4'
                      htmlFor='email-provider-resend'
                    >
                      <RadioGroupItem
                        value='resend'
                        id='email-provider-resend'
                      />
                      Resend API
                    </Label>
                  </RadioGroup>
                </FormControl>
                <FormDescription>
                  {t(
                    'Only the selected method sends email. The other method keeps its settings.'
                  )}
                </FormDescription>
                <FormMessage />
              </FormItem>
            )}
          />
          {provider === 'resend' ? (
            <>
              <FormField
                control={form.control}
                name='ResendFrom'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Sender email address')}</FormLabel>
                    <FormControl>
                      <Input
                        {...field}
                        autoComplete='off'
                        disabled={isSaving}
                        type='email'
                        placeholder='noreply@example.com'
                      />
                    </FormControl>
                    <FormDescription>
                      {t('The domain must be verified in Resend')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='ResendSenderName'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Sender name')}</FormLabel>
                    <FormControl>
                      <Input
                        {...field}
                        autoComplete='off'
                        disabled={isSaving}
                        placeholder='New API'
                      />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'The name recipients see. Leave blank to use the site name.'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={form.control}
                name='ResendApiKey'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Resend API key')}</FormLabel>
                    <FormControl>
                      <PasswordInput
                        {...field}
                        autoComplete='new-password'
                        disabled={isSaving}
                        placeholder={t('Enter new token to update')}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Leave blank to keep the existing key')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </>
          ) : (
            <>
              <FormField
                control={form.control}
                name='SMTPServer'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('SMTP Host')}</FormLabel>
                    <FormControl>
                      <Input
                        autoComplete='off'
                        placeholder={t('smtp.example.com')}
                        {...field}
                        onChange={(event) => field.onChange(event.target.value)}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Hostname or IP of your SMTP provider')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <div className='grid gap-6 md:grid-cols-2'>
                <FormField
                  control={form.control}
                  name='SMTPPort'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>{t('Port')}</FormLabel>
                      <FormControl>
                        <Input
                          autoComplete='off'
                          type='number'
                          placeholder='587'
                          {...field}
                          onChange={(event) =>
                            field.onChange(event.target.value)
                          }
                        />
                      </FormControl>
                      <FormDescription>
                        {t('Common ports include 25, 465, and 587')}
                      </FormDescription>
                      <FormMessage />
                    </FormItem>
                  )}
                />

                <FormItem>
                  <FormLabel>{t('SMTP encryption')}</FormLabel>
                  <FormControl>
                    <RadioGroup
                      value={getSmtpSecurityMode({
                        SMTPSSLEnabled: smtpSSL,
                        SMTPStartTLSEnabled: smtpStartTLS,
                      })}
                      onValueChange={(value) => {
                        const mode = value as SmtpSecurityMode
                        form.setValue('SMTPSSLEnabled', mode === 'ssl_tls', {
                          shouldDirty: true,
                        })
                        form.setValue(
                          'SMTPStartTLSEnabled',
                          mode === 'starttls',
                          {
                            shouldDirty: true,
                          }
                        )
                      }}
                      className='gap-3'
                    >
                      <div className='flex items-center gap-2'>
                        <RadioGroupItem value='none' id='smtp-security-none' />
                        <Label
                          htmlFor='smtp-security-none'
                          className='cursor-pointer font-normal'
                        >
                          {t('No encryption')}
                        </Label>
                      </div>
                      <div className='flex items-center gap-2'>
                        <RadioGroupItem
                          value='ssl_tls'
                          id='smtp-security-ssl-tls'
                        />
                        <Label
                          htmlFor='smtp-security-ssl-tls'
                          className='cursor-pointer font-normal'
                        >
                          {t('SSL/TLS')}
                        </Label>
                      </div>
                      <div className='flex items-center gap-2'>
                        <RadioGroupItem
                          value='starttls'
                          id='smtp-security-starttls'
                        />
                        <Label
                          htmlFor='smtp-security-starttls'
                          className='cursor-pointer font-normal'
                        >
                          {t('STARTTLS')}
                        </Label>
                      </div>
                    </RadioGroup>
                  </FormControl>
                  <FormDescription>
                    {t('Choose one SMTP transport security mode')}
                  </FormDescription>
                </FormItem>

                <FormField
                  control={form.control}
                  name='SMTPInsecureSkipVerify'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>
                          {t('Skip SMTP TLS certificate verification')}
                        </FormLabel>
                        <FormDescription>
                          {t(
                            'Allow self-signed or hostname-mismatched SMTP certificates'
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

                <FormField
                  control={form.control}
                  name='SMTPForceAuthLogin'
                  render={({ field }) => (
                    <SettingsSwitchItem>
                      <SettingsSwitchContent>
                        <FormLabel>{t('Force AUTH LOGIN')}</FormLabel>
                        <FormDescription>
                          {t(
                            'Force SMTP authentication using AUTH LOGIN method'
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
              </div>

              <FormField
                control={form.control}
                name='SMTPAccount'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Username')}</FormLabel>
                    <FormControl>
                      <Input
                        autoComplete='off'
                        placeholder={t('noreply@example.com')}
                        {...field}
                        onChange={(event) => field.onChange(event.target.value)}
                      />
                    </FormControl>
                    <FormDescription>
                      {t(
                        'Account used when authenticating with the SMTP server'
                      )}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='SMTPFrom'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('From Address')}</FormLabel>
                    <FormControl>
                      <Input
                        autoComplete='off'
                        placeholder={t('New API &lt;noreply@example.com&gt;')}
                        {...field}
                        onChange={(event) => field.onChange(event.target.value)}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Display name and email used in outgoing messages')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />

              <FormField
                control={form.control}
                name='SMTPToken'
                render={({ field }) => (
                  <FormItem>
                    <FormLabel>{t('Password / Access Token')}</FormLabel>
                    <FormControl>
                      <Input
                        autoComplete='off'
                        type='password'
                        placeholder={t('Enter new token to update')}
                        {...field}
                        onChange={(event) => field.onChange(event.target.value)}
                      />
                    </FormControl>
                    <FormDescription>
                      {t('Leave blank to keep the existing credential')}
                    </FormDescription>
                    <FormMessage />
                  </FormItem>
                )}
              />
            </>
          )}
          <SettingsControlGroup>
            <div className='flex flex-wrap items-start justify-between gap-3'>
              <div className='space-y-1'>
                <Label>{t('Send test email')}</Label>
                <p className='text-muted-foreground text-sm'>
                  {t(
                    'Send a short message through the saved email settings to verify delivery.'
                  )}
                </p>
                {form.formState.isDirty && (
                  <p className='text-muted-foreground text-xs'>
                    {t(
                      'The test uses the saved settings. Save your changes first.'
                    )}
                  </p>
                )}
              </div>
              <div className='flex flex-wrap gap-2'>
                <Button
                  type='button'
                  variant='outline'
                  onClick={() => openTestEmailDialog('test')}
                >
                  {t('Send test email')}
                </Button>
                <Button
                  type='button'
                  variant='outline'
                  onClick={() => openTestEmailDialog('quota_alert')}
                >
                  {t('Send sample quota reminder')}
                </Button>
                <Button
                  type='button'
                  variant='outline'
                  onClick={() => openTestEmailDialog('channel_alert')}
                >
                  {t('Send sample channel alert')}
                </Button>
              </div>
            </div>
          </SettingsControlGroup>
          <Dialog
            open={testEmailOpen}
            onOpenChange={setTestEmailOpen}
            title={testEmailTitle}
            description={t(
              'The test uses the saved settings. Save your changes first.'
            )}
            footer={
              <>
                <Button
                  variant='outline'
                  onClick={() => setTestEmailOpen(false)}
                >
                  {t('Cancel')}
                </Button>
                <Button
                  onClick={handleSendTestEmail}
                  disabled={sendingTestEmail}
                >
                  {t('Send')}
                </Button>
              </>
            }
          >
            <div className='space-y-2'>
              <Label htmlFor='test-email-recipient'>
                {t('Recipient email')}
              </Label>
              <Input
                id='test-email-recipient'
                type='email'
                autoComplete='off'
                value={testEmail}
                onChange={(event) => setTestEmail(event.target.value)}
              />
            </div>
          </Dialog>
          <SettingsControlGroup>
            <FormField
              control={form.control}
              name='QuotaRemindEnabled'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{t('Low balance reminder')}</FormLabel>
                    <FormDescription>
                      {t(
                        'Remind users through their chosen notification method when their balance drops below the threshold'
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

            {quotaRemindEnabled && (
              <SettingsControlChildren>
                <FormField
                  control={form.control}
                  name='QuotaRemindThreshold'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>
                        {t('Default reminder threshold')} ({getCurrencyLabel()})
                      </FormLabel>
                      <FormControl>
                        <Input
                          autoComplete='off'
                          type='number'
                          min={0}
                          step={tokensOnly ? 1 : 0.000001}
                          {...field}
                          onChange={(event) =>
                            field.onChange(event.target.value)
                          }
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </SettingsControlChildren>
            )}
          </SettingsControlGroup>

          <SettingsControlGroup>
            <FormField
              control={form.control}
              name='QuotaRemindScanEnabled'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{t('Daily balance scan')}</FormLabel>
                    <FormDescription>
                      {t(
                        'Scan all users once per interval and remind those below their threshold'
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
            <FormField
              control={form.control}
              name='ChannelBalanceAlertEnabled'
              render={({ field }) => (
                <SettingsSwitchItem>
                  <SettingsSwitchContent>
                    <FormLabel>{t('Channel balance alert')}</FormLabel>
                    <FormDescription>
                      {t(
                        'Notify administrators when a channel balance falls below the threshold'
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
            {channelBalanceAlertEnabled && (
              <SettingsControlChildren className='space-y-1.5 pb-1'>
                <FormField
                  control={form.control}
                  name='ChannelBalanceAlertThreshold'
                  render={({ field }) => (
                    <FormItem>
                      <FormLabel>
                        {t('Channel balance alert threshold')} (
                        {getCurrencyLabel()})
                      </FormLabel>
                      <FormControl>
                        <Input
                          autoComplete='off'
                          type='number'
                          min={0}
                          step={0.01}
                          {...field}
                          onChange={(event) =>
                            field.onChange(event.target.value)
                          }
                        />
                      </FormControl>
                      <FormMessage />
                    </FormItem>
                  )}
                />
              </SettingsControlChildren>
            )}
            <FormField
              control={form.control}
              name='BalanceAlertScanIntervalHours'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Alert scan interval (hours)')}</FormLabel>
                  <FormControl>
                    <Input
                      autoComplete='off'
                      type='number'
                      min={1}
                      max={720}
                      step={1}
                      {...field}
                      onChange={(event) => field.onChange(event.target.value)}
                    />
                  </FormControl>
                  <FormDescription>
                    {t('How often the balance scans run')}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </SettingsControlGroup>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
