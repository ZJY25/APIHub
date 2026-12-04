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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createRootRoute,
  createRoute,
  createRouter,
  createMemoryHistory,
  RouterProvider,
} from '@tanstack/react-router'
import {
  flexRender,
  getCoreRowModel,
  useReactTable,
} from '@tanstack/react-table'
import {
  render,
  screen,
  within,
  cleanup,
  waitFor,
  act,
} from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import i18n from 'i18next'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import type {
  ModelPricingConfig,
  ModelPricingEntry,
} from '@/features/model-pricing/api'
import { pricingOptions } from '@/features/model-pricing/pricing'
import { usePricingColumns } from '@/features/pricing/components/pricing-columns'
import type { PricingModel } from '@/features/pricing/types'
import fr from '@/i18n/locales/fr.json'
import zhCN from '@/i18n/locales/zh.json'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'
import {
  DEFAULT_CURRENCY_CONFIG,
  useSystemConfigStore,
} from '@/stores/system-config-store'

import { ModelsDialogs } from '../components/models-dialogs'
import { ModelsProvider } from '../components/models-provider'
import { ModelsTable } from '../components/models-table'
import type { Model } from '../types'

const metadata: Model = {
  id: 7,
  model_name: 'catalog-only',
  has_metadata: true,
  configured_channel_count: 0,
  name_rule: 0,
  status: 1,
  sync_official: 1,
  created_time: 1,
  updated_time: 1,
}
const channel: Model = {
  ...metadata,
  id: 0,
  model_name: 'channel-only',
  has_metadata: false,
  configured_channel_count: 1,
  status: 0,
  sync_official: 0,
}
const clients: QueryClient[] = []

function Page() {
  return (
    <ModelsProvider>
      <ModelsTable />
      <ModelsDialogs />
    </ModelsProvider>
  )
}

function CatalogPrice(props: { model: PricingModel }) {
  const columns = usePricingColumns({ tokenUnit: 'M' })
  const table = useReactTable({
    data: [props.model],
    columns,
    getCoreRowModel: getCoreRowModel(),
  })
  const cell = table
    .getRowModel()
    .rows[0].getAllCells()
    .find((item) => item.column.id === 'price')
  return (
    <div role='group' aria-label='Catalog price'>
      {cell && flexRender(cell.column.columnDef.cell, cell.getContext())}
    </div>
  )
}

async function renderList(
  items: Model[] = [
    metadata,
    channel,
    { ...channel, model_name: 'other-channel' },
  ],
  options: {
    pricing?: ModelPricingEntry[] | Promise<ModelPricingConfig>
    waitForPricing?: boolean
    initialUrl?: string
    total?: number
  } = {}
) {
  useAuthStore.getState().auth.setUser({ id: '1', username: 'admin', role: 100 })
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/models/' || url === '/api/models/search') {
      return {
        data: {
          success: true,
          data: { items, total: options.total ?? items.length },
        },
      }
    }
    if (url === '/api/status') {
      return {
        data: {
          success: true,
          data: {
            quota_display_type: 'USD',
            usd_exchange_rate: 1,
            quota_per_unit: 500000,
          },
        },
      }
    }
    if (url === '/api/models/7') {
      return { data: { success: true, data: metadata } }
    }
    if (url === '/api/option/model_pricing') {
      return {
        data: {
          success: true,
          data:
            options.pricing && !Array.isArray(options.pricing)
              ? await options.pricing
              : {
                  entries: options.pricing ?? [],
                  options: pricingOptions({}),
                  empty_version: 'empty',
                },
        },
      }
    }
    return { data: { success: true, data: { items: [] } } }
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  })
  clients.push(client)
  const root = createRootRoute()
  const authenticated = createRoute({
    getParentRoute: () => root,
    id: '_authenticated',
  })
  const models = createRoute({
    getParentRoute: () => authenticated,
    path: 'models/$section',
    component: Page,
  })
  const router = createRouter({
    routeTree: root.addChildren([authenticated.addChildren([models])]),
    history: createMemoryHistory({
      initialEntries: [options.initialUrl ?? '/models/metadata'],
    }),
  })
  await router.load()
  const result = render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
  if (items.length) {
    await screen.findByRole('button', { name: items[0].model_name })
  } else await screen.findByText('No Models Found')
  if (options.waitForPricing !== false) {
    await waitFor(() => expect(client.isFetching()).toBe(0))
  }
  return { ...result, get, router }
}

beforeEach(() => {
  useSystemConfigStore.getState().setConfig({
    currency: { ...DEFAULT_CURRENCY_CONFIG, quotaDisplayType: 'USD' },
  })
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  i18n.addResourceBundle('fr', 'translation', fr.translation, true, true)
  i18n.addResourceBundle('zhCN', 'translation', zhCN.translation, true, true)
})

afterEach(async () => {
  cleanup()
  clients.splice(0).forEach((client) => client.clear())
  useAuthStore.getState().auth.reset()
  useSystemConfigStore
    .getState()
    .setConfig({ currency: { ...DEFAULT_CURRENCY_CONFIG } })
  await i18n.changeLanguage('en')
})

it('requests channel models and explains channel availability in the connections column', async () => {
  const { get } = await renderList()
  expect(get).toHaveBeenCalledWith('/api/models/', {
    params: expect.objectContaining({ include_channel_models: true }),
  })
  expect(screen.getAllByText('Missing metadata')).toHaveLength(2)
  expect(screen.getAllByText('Channels 0')).toHaveLength(3)
  expect(
    screen.queryByText('No channel is configured for this model.')
  ).not.toBeInTheDocument()
  const trigger = screen.getAllByText('Channels 0')[0]
  expect(trigger).toHaveAttribute(
    'title',
    'No channel is configured for this model.'
  )
  const user = userEvent.setup()
  await user.click(screen.getByRole('button', { name: 'catalog-only' }))
  await user.click(screen.getByRole('tab', { name: 'Channels' }))
  expect(
    screen.getByText('No channel is configured for this model.')
  ).toBeVisible()
})

it('keeps channel rows individually selectable and disables metadata mutations for mixed selection', async () => {
  await renderList()
  const user = userEvent.setup()
  await user.click(
    screen.getByRole('checkbox', { name: 'Select channel-only' })
  )
  expect(
    screen.getByRole('checkbox', { name: 'Select channel-only' })
  ).toBeChecked()
  expect(
    screen.getByRole('checkbox', { name: 'Select other-channel' })
  ).not.toBeChecked()
  await user.click(
    screen.getByRole('checkbox', { name: 'Select catalog-only' })
  )
  expect(
    screen.getByRole('checkbox', { name: 'Select channel-only' })
  ).toBeChecked()
  const toolbar = screen.getByRole('toolbar', { name: /Bulk actions/ })
  for (const name of [
    'Change vendor',
    'Clear vendor',
    'Enable selected models',
    'Disable selected models',
    'Delete selected models',
  ]) {
    expect(within(toolbar).getByRole('button', { name })).toBeDisabled()
  }
  expect(
    within(toolbar).getByRole('button', { name: 'Copy model names' })
  ).toBeEnabled()
  await user.click(
    screen.getByRole('checkbox', { name: 'Select channel-only' })
  )
  expect(
    within(toolbar).getByRole('button', { name: 'Delete selected models' })
  ).toBeEnabled()
})

it('keeps long model names and translated channel labels truncated inside their existing cells', async () => {
  const longName =
    'provider/very-long-channel-model-with-detailed-version-and-context-window'
  await renderList([
    { ...channel, model_name: longName },
    { ...metadata, status: 0 },
  ])
  expect(screen.getByText(longName)).toHaveClass('truncate')
  expect(screen.getByText('Add metadata')).toHaveClass('truncate')
  await act(async () => {
    await i18n.changeLanguage('fr')
  })
  const label = screen.getAllByText(
    i18n.t('Channels {{channels}}', {
      channels: 0,
    })
  )[0]
  expect(label).toHaveClass('whitespace-normal', 'sm:truncate')
  expect(label).toHaveAttribute('tabindex', '0')
  await act(async () => {
    await i18n.changeLanguage('zhCN')
  })
  expect(screen.getByText('缺元数据')).toBeVisible()
  expect(screen.getAllByText('渠道 0')).toHaveLength(2)
})

it('prefills and creates metadata only when the user explicitly saves it', async () => {
  await renderList([channel])
  const post = vi.spyOn(api, 'post').mockResolvedValue({
    data: { success: true, data: { ...channel, id: 9, has_metadata: true } },
  })
  const user = userEvent.setup()
  await user.click(screen.getByRole('button', { name: 'Add metadata' }))
  expect(screen.getByRole('textbox', { name: 'Model Name *' })).toHaveValue(
    'channel-only'
  )
  expect(post).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: 'Save metadata' }))
  await waitFor(() =>
    expect(post).toHaveBeenCalledWith(
      '/api/models/',
      expect.objectContaining({ model_name: 'channel-only' }),
      expect.anything()
    )
  )
})

it('keeps prices and channel explanations readable in the mobile card and detail drawer', async () => {
  const originalMatchMedia = window.matchMedia
  vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
    ...originalMatchMedia(query),
    matches: query === '(max-width: 640px)',
  }))
  await renderList([metadata], {
    pricing: [
      {
        model_name: metadata.model_name,
        version: 'v1',
        configured: {},
        effective: { ModelRatio: 0.625, CompletionRatio: 8 },
      },
    ],
  })
  const price = screen.getByRole('button', {
    name: 'View pricing for catalog-only',
  })
  expect(within(price).getByText('1.25')).toHaveClass('whitespace-normal')
  expect(within(price).getByText('USD / 1M tokens')).toHaveClass(
    'whitespace-normal'
  )
  expect(screen.getByText('Channels 0')).toHaveClass('whitespace-normal')
  const user = userEvent.setup()
  await user.click(screen.getByRole('button', { name: 'catalog-only' }))
  await user.click(screen.getByRole('tab', { name: 'Channels' }))
  expect(
    screen.getByText('No channel is configured for this model.')
  ).toBeVisible()
})

it.each([
  {
    name: 'legacy',
    effective: { ModelRatio: 1.5, CompletionRatio: 5, CacheRatio: 0.1 },
    catalog: { model_ratio: 1.5, completion_ratio: 5 },
    text: 'Input3Output15',
    dynamic: false,
  },
  {
    name: 'single-expression',
    effective: {
      'billing_setting.billing_mode': 'tiered_expr',
      'billing_setting.billing_expr': 'tier("base", p * 3 + c * 15 + cr * 0.3)',
    },
    catalog: {
      billing_mode: 'tiered_expr',
      billing_expr: 'tier("base", p * 3 + c * 15 + cr * 0.3)',
    },
    text: 'Input3Output15',
    dynamic: true,
  },
  {
    name: 'tier-expression',
    effective: {
      'billing_setting.billing_mode': 'tiered_expr',
      'billing_setting.billing_expr':
        'len <= 200000 ? tier("standard", p * 3 + c * 15) : tier("long", p * 6 + c * 22.5)',
    },
    catalog: {
      billing_mode: 'tiered_expr',
      billing_expr:
        'len <= 200000 ? tier("standard", p * 3 + c * 15) : tier("long", p * 6 + c * 22.5)',
    },
    text: 'Input3Output15',
    dynamic: true,
  },
  {
    name: 'free-request',
    effective: { ModelPrice: 0 },
    catalog: { quota_type: 1, model_price: 0 },
    text: 'Per-request0USD/request',
    dynamic: false,
  },
  {
    name: 'free-tokens',
    effective: { ModelRatio: 0, CompletionRatio: 2 },
    catalog: { model_ratio: 0, completion_ratio: 2 },
    text: 'Input0Output0',
    dynamic: false,
  },
  {
    name: 'free-expression',
    effective: {
      'billing_setting.billing_mode': 'tiered_expr',
      'billing_setting.billing_expr': 'tier("free", p * 0 + c * 0)',
    },
    catalog: {
      billing_mode: 'tiered_expr',
      billing_expr: 'tier("free", p * 0 + c * 0)',
    },
    text: 'Input0Output0',
    dynamic: true,
  },
])(
  'shows $name effective pricing without requiring a listed model',
  async ({ name, effective, catalog, text, dynamic }) => {
    const model = { ...channel, model_name: name }
    await renderList([model], {
      pricing: [{ model_name: name, version: 'v1', configured: {}, effective }],
    })
    const button = screen.getByRole('button', {
      name: `View pricing for ${name}`,
    })
    expect(button).not.toHaveTextContent('Unset price')
    if (dynamic) {
      expect(button).toHaveTextContent('Dynamic Pricing')
      expect(button).not.toHaveTextContent(text)
      return
    }
    expect(button.textContent?.replaceAll(/\s/g, '')).toContain(text)
    expect(button).not.toHaveTextContent('Cache')
    render(
      <CatalogPrice
        model={{
          id: 1,
          model_name: name,
          quota_type: 0,
          model_ratio: 0,
          completion_ratio: 0,
          ...catalog,
        }}
      />
    )
    expect(button.textContent).toBe(
      screen.getByRole('group', { name: 'Catalog price' }).textContent
    )
  }
)

it('shows a usage-based marker in the list and keeps the detailed price ranges in the drawer', async () => {
  const expression =
    'u("mode") == "pro" ? tier("pro", u("seconds") * 0.8) : tier("std", u("seconds") * 0.4)'
  const schema = {
    seconds: { type: 'number' as const, unit: 'second' as const },
    mode: { enum: ['std', 'pro'] },
  }
  await renderList([channel], {
    pricing: [
      {
        model_name: channel.model_name,
        version: 'v1',
        configured: {},
        effective: {
          'billing_setting.billing_mode': 'tiered_expr',
          'billing_setting.billing_expr': expression,
        },
        usage_schema: schema,
      },
    ],
  })
  const button = screen.getByRole('button', {
    name: 'View pricing for channel-only',
  })
  expect(button).toHaveTextContent('Usage-based billing')
  expect(button).not.toHaveTextContent('0.4')
  expect(button).not.toHaveTextContent('/s')
  await userEvent.click(button)
  const preview = await screen.findByRole('region', { name: 'Current Billing' })
  expect(preview).toHaveTextContent('0.4 – 0.8')
  expect(preview).toHaveTextContent('/s')
  expect(preview).toHaveTextContent('2 tiers')
  expect(preview).not.toHaveTextContent('1M tokens')
})

it('opens the effective expression breakdown from the price without creating metadata', async () => {
  const expression =
    '(len <= 200000 ? tier("standard", p * 3 + c * 15 + cr * 0.3) : tier("long", p * 6 + c * 22.5 + cr * 0.6)) * (header("x-priority") == "high" ? 2 : 1)'
  await renderList([channel], {
    pricing: [
      {
        model_name: channel.model_name,
        version: 'v1',
        configured: {},
        effective: {
          'billing_setting.billing_mode': 'tiered_expr',
          'billing_setting.billing_expr': expression,
        },
      },
    ],
  })
  const write = vi.spyOn(api, 'post')
  await userEvent.click(
    screen.getByRole('button', { name: 'View pricing for channel-only' })
  )
  const preview = await screen.findByRole('region', { name: 'Current Billing' })
  expect(preview).toHaveTextContent('standard')
  expect(preview).toHaveTextContent('long')
  expect(preview).toHaveTextContent('0.3')
  expect(preview).toHaveTextContent('0.6')
  expect(preview).toHaveTextContent('x-priority')
  expect(write).not.toHaveBeenCalled()
})

it('shows an unrecognized expression as dynamic pricing and retains its full source in pricing details', async () => {
  const expression = 'tier("custom", max(p * 2 + c * 8, 100))'
  await renderList([channel], {
    pricing: [
      {
        model_name: channel.model_name,
        version: 'v1',
        configured: {},
        effective: {
          'billing_setting.billing_mode': 'tiered_expr',
          'billing_setting.billing_expr': expression,
        },
      },
    ],
  })
  const button = screen.getByRole('button', {
    name: 'View pricing for channel-only',
  })
  expect(button).toHaveTextContent('Dynamic Pricing')
  expect(button).not.toHaveTextContent('$2')
  expect(button).not.toHaveTextContent(expression)
  await userEvent.click(button)
  const preview = await screen.findByRole('region', { name: 'Current Billing' })
  expect(preview).toHaveTextContent(expression)
})

it('distinguishes pending and failed pricing requests from an unset price', async () => {
  let rejectPricing: (reason: Error) => void = () => {}
  const pricing = new Promise<ModelPricingConfig>((_resolve, reject) => {
    rejectPricing = reject
  })
  await renderList([channel], { pricing, waitForPricing: false })
  expect(screen.getByText('Loading...')).toBeVisible()
  expect(screen.queryByText('Unset price')).not.toBeInTheDocument()
  await act(async () => rejectPricing(new Error('pricing unavailable')))
  expect(await screen.findByText('Failed to load model pricing')).toBeVisible()
  expect(screen.queryByText('Unset price')).not.toBeInTheDocument()
})

it('keeps all columns while collapsing tags and connection counts', async () => {
  await renderList([
    {
      ...channel,
      tags: 'Tools,Files,Vision',
      bound_channels: [{ name: 'Main', type: 1 }],
    },
  ])
  expect(screen.getByText('Channels 1')).toBeVisible()
  expect(
    screen.getByRole('columnheader', { name: 'Sync policy' })
  ).toBeVisible()
  expect(screen.getByRole('columnheader', { name: 'Tags' })).toBeVisible()
  expect(screen.getByText('Tools')).toBeVisible()
  expect(screen.queryByText('Files')).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole('button', { name: 'Show all tags' }))
  expect(await screen.findByText('Files')).toBeVisible()
  expect(screen.getByText('Vision')).toBeVisible()
})

it('keeps an active status filter when its server result is empty', async () => {
  const { get } = await renderList([], {
    initialUrl: '/models/metadata?status=%5B%22disabled%22%5D',
  })
  expect(screen.getByText('No Models Found')).toBeVisible()
  expect(screen.getByText('Try adjusting your search')).toBeVisible()
  expect(
    screen.getByRole('button', { name: /Status.*Disabled/ })
  ).toBeVisible()
  expect(get).toHaveBeenCalledWith('/api/models/search', {
    params: expect.objectContaining({ status: 'disabled', p: 1 }),
  })
})

it.each([
  { type: 'CUSTOM' as const, caption: '🐱 / 1M tokens' },
  { type: 'TOKENS' as const, caption: 'USD / 1M tokens' },
])(
  'uses one currency caption in $type mode without replacing prices with quota counts',
  async ({ type, caption }) => {
    useSystemConfigStore.getState().setConfig({
      currency: {
        ...DEFAULT_CURRENCY_CONFIG,
        quotaDisplayType: type,
        customCurrencySymbol: '🐱',
        customCurrencyExchangeRate: 1,
      },
    })
    await renderList([channel], {
      pricing: [
        {
          model_name: channel.model_name,
          version: 'v1',
          configured: {},
          effective: { ModelRatio: 0.25, CompletionRatio: 2 },
        },
      ],
    })
    const button = screen.getByRole('button', {
      name: 'View pricing for channel-only',
    })
    expect(button.textContent?.replaceAll(/\s/g, '')).toContain(
      'Input0.5Output1'
    )
    expect(within(button).getByText(caption)).toBeVisible()
    if (type === 'CUSTOM') {
      expect(button.textContent?.match(/🐱/g)).toHaveLength(1)
    }
  }
)
