'use client'

import type React from 'react'

import type { FormState } from '@/packages/core/lib/form-state'
import { Alert, AlertDescription } from '@/packages/ui/components/ui/alert'
import { Button } from '@/packages/ui/components/ui/button'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { AlertCircle, CheckCircle2 } from 'lucide-react'
import { useFormStatus } from 'react-dom'

import { cn } from '@/lib/utils'

/** Form-level error/success message from a server action. */
export function FormAlert({ state }: { state: FormState }) {
  if (state.error) {
    return (
      <Alert
        variant="destructive"
        className="border-destructive/30 bg-destructive/5"
      >
        <AlertCircle />
        <AlertDescription>{state.error}</AlertDescription>
      </Alert>
    )
  }
  if (state.success) {
    return (
      <Alert className="border-primary/30 bg-primary/5">
        <CheckCircle2 className="text-primary" />
        <AlertDescription className="text-foreground">
          {state.success}
        </AlertDescription>
      </Alert>
    )
  }
  return null
}

interface TextFieldProps extends React.ComponentProps<typeof Input> {
  name: string
  label: React.ReactNode
  state: FormState
  hint?: React.ReactNode
  /** Extra element aligned right of the label (e.g. "Forgot password?"). */
  aside?: React.ReactNode
}

/** Labelled input wired to a server action's field errors and preserved values. */
export function TextField({
  name,
  label,
  state,
  hint,
  aside,
  className,
  defaultValue,
  ...props
}: TextFieldProps) {
  const error = state.fieldErrors?.[name]
  const id = props.id ?? `field-${name}`

  return (
    <div className="grid gap-2">
      <div className="flex items-center justify-between gap-2">
        <Label htmlFor={id}>{label}</Label>
        {aside}
      </div>
      <Input
        id={id}
        name={name}
        defaultValue={state.values?.[name] ?? defaultValue}
        aria-invalid={error ? true : undefined}
        aria-describedby={
          error ? `${id}-error` : hint ? `${id}-hint` : undefined
        }
        className={cn('h-11', className)}
        {...props}
      />
      {error ? (
        <p id={`${id}-error`} className="text-sm text-destructive">
          {error}
        </p>
      ) : hint ? (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
    </div>
  )
}

export function FieldErrorText({
  state,
  name,
}: {
  state: FormState
  name: string
}) {
  const error = state.fieldErrors?.[name]
  return error ? <p className="text-sm text-destructive">{error}</p> : null
}

/** Submit button that shows a spinner while its form's action is pending. */
export function SubmitButton({
  children,
  className,
  disabled,
  ...props
}: React.ComponentProps<typeof Button>) {
  const { pending } = useFormStatus()
  return (
    <Button
      type="submit"
      disabled={pending || disabled}
      className={cn('h-11 w-full rounded-full', className)}
      {...props}
    >
      {pending && <Spinner />}
      {children}
    </Button>
  )
}
