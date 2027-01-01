'use client'

import { useActionState, useState } from 'react'

import { useFormDirty } from '@/packages/core/hooks/use-dirty'
import {
  type FormState,
  initialFormState,
} from '@/packages/core/lib/form-state'
import type { AdminTaxRate, AdminTaxRates } from '@/packages/core/types/admin'
import {
  FieldErrorText,
  FormAlert,
  SubmitButton,
  TextField,
} from '@/packages/ui/components/auth/form'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/packages/ui/components/ui/command'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/packages/ui/components/ui/dialog'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/packages/ui/components/ui/popover'
import { Check, ChevronsUpDown, Pencil, Plus } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { cn } from '@/lib/utils'

import { saveTaxRateAction } from '../config-actions'

export function TaxRateDialog({
  taxRate,
  countries,
  used,
}: {
  taxRate: AdminTaxRate | null
  countries: AdminTaxRates['countries']
  used: string[]
}) {
  const t = useTranslations('admin.taxRates')
  const tCommon = useTranslations('admin.common')
  const [open, setOpen] = useState(false)
  const [pickerOpen, setPickerOpen] = useState(false)
  const [country, setCountry] = useState(taxRate?.country ?? '')

  const [state, action] = useActionState(
    async (previous: FormState, formData: FormData) => {
      const result = await saveTaxRateAction(
        taxRate?.id ?? null,
        previous,
        formData
      )
      if (result.success) {
        toast.success(result.success)
        setOpen(false)
        if (!taxRate) setCountry('')
        return initialFormState
      }
      return result
    },
    initialFormState
  )
  const { dirty, formProps } = useFormDirty(state)

  const selected = countries.find((option) => option.code === country)

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        {taxRate ? (
          <Button
            variant="ghost"
            size="icon"
            className="size-8 rounded-full text-muted-foreground"
            aria-label={tCommon('edit')}
          >
            <Pencil className="size-4" />
          </Button>
        ) : (
          <Button className="rounded-full">
            <Plus className="size-4" />
            {t('new')}
          </Button>
        )}
      </DialogTrigger>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{taxRate ? t('editTitle') : t('new')}</DialogTitle>
          <DialogDescription>{t('dialogHint')}</DialogDescription>
        </DialogHeader>
        <form action={action} {...formProps} className="grid gap-4">
          <FormAlert state={state} />
          <div className="grid gap-2">
            <Label htmlFor="country">{t('country')}</Label>
            <input type="hidden" name="country" value={country} />
            <Popover open={pickerOpen} onOpenChange={setPickerOpen} modal>
              <PopoverTrigger asChild>
                <Button
                  id="country"
                  type="button"
                  variant="outline"
                  role="combobox"
                  aria-expanded={pickerOpen}
                  className="h-11 w-full justify-between font-normal"
                >
                  <span
                    className={cn(
                      'truncate',
                      !selected && 'text-muted-foreground'
                    )}
                  >
                    {selected?.name ?? t('pickCountry')}
                  </span>
                  <ChevronsUpDown className="size-4 shrink-0 opacity-50" />
                </Button>
              </PopoverTrigger>
              <PopoverContent
                className="w-(--radix-popover-trigger-width) p-0"
                align="start"
              >
                <Command>
                  <CommandInput placeholder={t('findCountry')} />
                  <CommandList>
                    <CommandEmpty>{tCommon('noResults')}</CommandEmpty>
                    {countries.map((option) => {
                      const taken =
                        used.includes(option.code) &&
                        option.code !== taxRate?.country
                      return (
                        <CommandItem
                          key={option.code}
                          value={`${option.name} ${option.code}`}
                          disabled={taken}
                          onSelect={() => {
                            setCountry(option.code)
                            setPickerOpen(false)
                          }}
                        >
                          <Check
                            className={cn(
                              'size-4',
                              option.code === country
                                ? 'opacity-100'
                                : 'opacity-0'
                            )}
                          />
                          <span className="min-w-0 flex-1 truncate">
                            {option.name}
                          </span>
                          {taken ? (
                            <span className="text-xs text-muted-foreground">
                              {t('hasRate')}
                            </span>
                          ) : (
                            option.code !== 'all' && (
                              <span className="font-mono text-xs text-muted-foreground">
                                {option.code}
                              </span>
                            )
                          )}
                        </CommandItem>
                      )
                    })}
                  </CommandList>
                </Command>
              </PopoverContent>
            </Popover>
            <FieldErrorText state={state} name="country" />
          </div>
          <TextField
            name="name"
            label={t('name')}
            state={state}
            defaultValue={taxRate?.name}
            placeholder="VAT"
            required
          />
          <div className="grid gap-2">
            <Label htmlFor="rate">{t('rate')}</Label>
            <div className="relative">
              <Input
                id="rate"
                name="rate"
                type="number"
                step="0.01"
                min={0}
                max={100}
                defaultValue={state.values?.rate ?? taxRate?.rate ?? ''}
                className="h-11 pr-9"
                required
              />
              <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-sm text-muted-foreground">
                %
              </span>
            </div>
            <FieldErrorText state={state} name="rate" />
          </div>
          <SubmitButton disabled={!country || (!!taxRate && !dirty)}>
            {taxRate ? tCommon('save') : t('new')}
          </SubmitButton>
        </form>
      </DialogContent>
    </Dialog>
  )
}
