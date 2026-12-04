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
import { ChevronsUpDown, Check, CpuIcon } from 'lucide-react'
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import {
  Drawer,
  DrawerContent,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from '@/components/ui/drawer'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { useIsMobile } from '@/hooks/use-mobile'
import { cn } from '@/lib/utils'

import {
  modelSelectorLayoutClasses,
  scrollSelectedOptionIntoView,
} from './model-selector/layout'

interface ModelOption {
  label: string
  value: string
  category?: string
  description?: string
}

export interface ModelSelectorProps {
  selectedModel: string
  models: ModelOption[]
  onModelChange: (value: string) => void
  className?: string
  disabled?: boolean
}

/**
 * Model Selector Component
 * Styled following Scira's form-component design patterns
 */
export const ModelSelector: React.FC<ModelSelectorProps> = React.memo(
  ({ selectedModel, models, onModelChange, className, disabled = false }) => {
    const { t } = useTranslation()
    const [open, setOpen] = useState(false)
    const [searchQuery, setSearchQuery] = useState('')
    const isMobile = useIsMobile()
    const selectedModelOptionRef = useRef<HTMLDivElement | null>(null)

    const currentModel = useMemo(
      () => models.find((model) => model.value === selectedModel),
      [models, selectedModel]
    )

    const filteredModels = useMemo(() => {
      const query = searchQuery.trim().toLowerCase()
      if (!query) {
        return models
      }

      return models.filter((model) => {
        const searchableText = [
          model.label,
          model.value,
          model.description || '',
          model.category || '',
        ]
          .join(' ')
          .toLowerCase()

        return searchableText.includes(query)
      })
    }, [models, searchQuery])

    const handleModelChange = useCallback(
      (value: string) => {
        onModelChange(value)
        setOpen(false)
        setSearchQuery('')
      },
      [onModelChange]
    )

    useEffect(() => {
      if (!open) {
        return
      }

      let secondFrameId = 0
      const firstFrameId = window.requestAnimationFrame(() => {
        secondFrameId = window.requestAnimationFrame(() => {
          scrollSelectedOptionIntoView(selectedModelOptionRef.current)
        })
      })

      return () => {
        window.cancelAnimationFrame(firstFrameId)
        window.cancelAnimationFrame(secondFrameId)
      }
    }, [open, selectedModel])

    const renderTrigger = () => (
      <Button
        aria-expanded={open}
        className={cn(
          'h-8 max-w-[15rem] justify-start gap-2 border px-2.5 font-medium shadow-none',
          'bg-background/80 hover:bg-accent/70 text-foreground',
          'focus:!ring-0 focus:!outline-none',
          className
        )}
        disabled={disabled}
        role='combobox'
        size='sm'
        variant='outline'
      >
        <CpuIcon className='text-muted-foreground size-4 shrink-0' />
        <span className='min-w-0 truncate text-xs'>
          {currentModel?.label || t('Model')}
        </span>
        <ChevronsUpDown className='text-muted-foreground ml-auto size-3.5 shrink-0 opacity-60' />
      </Button>
    )

    const renderModelList = () => (
      <Command
        className={cn(
          'min-w-0 rounded-lg border-0 bg-transparent p-1',
          !isMobile && modelSelectorLayoutClasses.modelCommand
        )}
        filter={() => 1}
        shouldFilter={false}
      >
        <CommandInput
          className='h-8 text-[13px]'
          onValueChange={setSearchQuery}
          placeholder={t('Search models...')}
          value={searchQuery}
        />
        <CommandList
          className={
            isMobile ? 'max-h-[45vh]' : modelSelectorLayoutClasses.modelList
          }
        >
          {filteredModels.length === 0 ? (
            <div className='text-muted-foreground px-3 py-8 text-center text-[12px] leading-5'>
              {t('No model found.')}
            </div>
          ) : (
            <CommandGroup className='p-1'>
              {filteredModels.map((model) => (
                <CommandItem
                  className={cn(
                    modelSelectorLayoutClasses.modelItem,
                    selectedModel === model.value
                      ? modelSelectorLayoutClasses.selectedModelItem
                      : modelSelectorLayoutClasses.unselectedModelItem
                  )}
                  key={model.value}
                  onSelect={handleModelChange}
                  ref={
                    selectedModel === model.value
                      ? selectedModelOptionRef
                      : undefined
                  }
                  value={model.value}
                >
                  <span
                    className={cn(
                      'min-w-0 truncate',
                      selectedModel === model.value
                        ? modelSelectorLayoutClasses.selectedModelText
                        : modelSelectorLayoutClasses.unselectedModelText
                    )}
                  >
                    {model.label}
                  </span>
                  <Check
                    className={cn(
                      'size-3.5 shrink-0',
                      selectedModel === model.value
                        ? 'opacity-100'
                        : 'opacity-0'
                    )}
                  />
                </CommandItem>
              ))}
            </CommandGroup>
          )}
        </CommandList>
      </Command>
    )

    const renderContent = () => (
      <div
        className={
          isMobile ? 'p-2' : modelSelectorLayoutClasses.desktopContent
        }
      >
        <div
          className={cn(
            'min-w-0 overflow-hidden rounded-lg border',
            !isMobile && modelSelectorLayoutClasses.modelColumn
          )}
        >
          {renderModelList()}
        </div>
      </div>
    )

    return isMobile ? (
      <Drawer open={open} onOpenChange={setOpen}>
        <DrawerTrigger asChild>{renderTrigger()}</DrawerTrigger>
        <DrawerContent className='flex max-h-[80vh] min-h-[60vh] flex-col'>
          <DrawerHeader className='pb-3 text-left'>
            <DrawerTitle>{t('Select Model')}</DrawerTitle>
          </DrawerHeader>
          <div className='min-h-0 flex-1 overflow-y-auto px-4 pb-5'>
            {renderContent()}
          </div>
        </DrawerContent>
      </Drawer>
    ) : (
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger render={renderTrigger()} />
        <PopoverContent
          align='end'
          className={cn(
            'bg-popover z-50 w-[20rem] max-w-[calc(100vw-2rem)] rounded-xl border p-0 shadow-lg',
            modelSelectorLayoutClasses.desktopPanel
          )}
          collisionPadding={8}
          side='top'
          sideOffset={8}
        >
          {renderContent()}
        </PopoverContent>
      </Popover>
    )
  }
)

ModelSelector.displayName = 'ModelSelector'
