'use client'

import type React from 'react'

import { useTranslations } from 'next-intl'

import { Checkbox } from '@/packages/ui/components/ui/checkbox'
import { Label } from '@/packages/ui/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/packages/ui/components/ui/radio-group'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/packages/ui/components/ui/select'
import type { FormState } from '@/packages/core/lib/form-state'
import type { CustomPropertyField } from '@/packages/core/types/api'

import { FieldErrorText, TextField } from './form'

interface CustomPropertyInputProps {
  property: CustomPropertyField
  state: FormState
  value?: string | null
  disabled?: boolean
  hint?: React.ReactNode
}

export function CustomPropertyInput({ property, state, value, disabled, hint }: CustomPropertyInputProps) {
  const t = useTranslations('common')
  const name = `properties[${property.key}]`
  const id = `property-${property.key}`
  const defaultValue = state.values?.[name] ?? value ?? undefined
  const label = (
    <>
      {property.name}
      {!property.required && <span className="font-normal text-muted-foreground"> ({t('optional')})</span>}
    </>
  )

  switch (property.type) {
    case 'checkbox':
      return (
        <div className="grid gap-1">
          <div className="flex items-center gap-2">
            <Checkbox id={id} name={name} value="1" required={property.required} defaultChecked={defaultValue === '1'} disabled={disabled} />
            <Label htmlFor={id} className="font-normal">
              {label}
            </Label>
          </div>
          <FieldErrorText state={state} name={name} />
        </div>
      )

    case 'radio':
      return (
        <div className="grid gap-2">
          <Label>{label}</Label>
          <RadioGroup name={name} required={property.required} defaultValue={defaultValue} disabled={disabled}>
            {(property.allowed_values ?? []).map((value) => (
              <div key={value} className="flex items-center gap-2">
                <RadioGroupItem id={`${id}-${value}`} value={value} />
                <Label htmlFor={`${id}-${value}`} className="font-normal">
                  {value}
                </Label>
              </div>
            ))}
          </RadioGroup>
          <FieldErrorText state={state} name={name} />
        </div>
      )

    case 'select':
      return (
        <div className="grid gap-2">
          <Label htmlFor={id}>{label}</Label>
          <Select name={name} required={property.required} defaultValue={defaultValue} disabled={disabled}>
            <SelectTrigger id={id} className="h-11 w-full">
              <SelectValue placeholder={t('selectPlaceholder', { name: property.name })} />
            </SelectTrigger>
            <SelectContent>
              {(property.allowed_values ?? []).map((value) => (
                <SelectItem key={value} value={value}>
                  {value}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <FieldErrorText state={state} name={name} />
        </div>
      )

    default:
      return (
        <TextField
          id={id}
          name={name}
          type={property.type === 'number' ? 'number' : property.type === 'date' ? 'date' : 'text'}
          label={label}
          state={state}
          hint={hint ?? property.description}
          required={property.required}
          defaultValue={defaultValue}
          disabled={disabled}
        />
      )
  }
}
