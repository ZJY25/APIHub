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
export type ModelPricingDefaultsSource = {
  ModelPrice: string
  ModelRatio: string
  CacheRatio: string
  CreateCacheRatio: string
  CompletionRatio: string
  ImageRatio: string
  AudioRatio: string
  AudioCompletionRatio: string
  ExposeRatioEnabled: boolean
  'billing_setting.billing_mode': string
  'billing_setting.billing_expr': string
  'billing_setting.plugin_billing_expr': string
}

export type ModelPricingDefaults = {
  ModelPrice: string
  ModelRatio: string
  CacheRatio: string
  CreateCacheRatio: string
  CompletionRatio: string
  ImageRatio: string
  AudioRatio: string
  AudioCompletionRatio: string
  ExposeRatioEnabled: boolean
  BillingMode: string
  BillingExpr: string
  PluginBillingExpr: string
}

export function getModelPricingDefaults(
  settings: ModelPricingDefaultsSource
): ModelPricingDefaults {
  return {
    ModelPrice: settings.ModelPrice,
    ModelRatio: settings.ModelRatio,
    CacheRatio: settings.CacheRatio,
    CreateCacheRatio: settings.CreateCacheRatio,
    CompletionRatio: settings.CompletionRatio,
    ImageRatio: settings.ImageRatio,
    AudioRatio: settings.AudioRatio,
    AudioCompletionRatio: settings.AudioCompletionRatio,
    ExposeRatioEnabled: settings.ExposeRatioEnabled,
    BillingMode: settings['billing_setting.billing_mode'],
    BillingExpr: settings['billing_setting.billing_expr'],
    PluginBillingExpr: settings['billing_setting.plugin_billing_expr'],
  }
}
