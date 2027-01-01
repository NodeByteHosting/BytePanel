'use client'

import { useMemo, useState } from 'react'

import { Button } from '@/packages/ui/components/ui/button'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import {
  Elements,
  PaymentElement,
  useElements,
  useStripe,
} from '@stripe/react-stripe-js'
import { type Appearance, type Stripe, loadStripe } from '@stripe/stripe-js'
import { useTranslations } from 'next-intl'

import { cssVarToHex, luminance } from '@/lib/css-color'

const stripeByKey = new Map<string, Promise<Stripe | null>>()

function getStripe(publishableKey: string) {
  if (!stripeByKey.has(publishableKey))
    stripeByKey.set(publishableKey, loadStripe(publishableKey))
  return stripeByKey.get(publishableKey)!
}

/** Stripe Elements styled with the active panel theme's tokens. */
const STRIPE_FONTS = [
  {
    cssSrc:
      'https://fonts.googleapis.com/css2?family=Geist:wght@400;500;600&display=swap',
  },
]

function themeAppearance(): Appearance {
  const background = cssVarToHex('--card', '#0f172a')
  return {
    theme: luminance(background) < 0.5 ? 'night' : 'stripe',
    variables: {
      colorPrimary: cssVarToHex('--primary', '#2563eb'),
      colorBackground: background,
      colorText: cssVarToHex('--foreground', '#f8fafc'),
      colorDanger: cssVarToHex('--destructive', '#dc2626'),
      borderRadius: '10px',
      fontFamily: 'Geist, system-ui, -apple-system, "Segoe UI", sans-serif',
    },
  }
}

interface StripePaymentProps {
  clientSecret: string
  publishableKey: string
  returnUrl: string
  amount: string
  /** Called when the payment completed without leaving the page (e.g. cards without 3-D Secure redirect). */
  onCompleted: (paymentIntentId: string) => void
}

export function StripePayment(props: StripePaymentProps) {
  // Read the theme once when the payment form opens (it only renders client-side, after a click)
  const appearance = useMemo(() => themeAppearance(), [])

  return (
    <Elements
      stripe={getStripe(props.publishableKey)}
      options={{
        clientSecret: props.clientSecret,
        appearance,
        fonts: STRIPE_FONTS,
      }}
    >
      <StripeForm {...props} />
    </Elements>
  )
}

function StripeForm({ returnUrl, amount, onCompleted }: StripePaymentProps) {
  const t = useTranslations('payments')
  const stripe = useStripe()
  const elements = useElements()
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!stripe || !elements) return

    setSubmitting(true)
    setError(null)

    const result = await stripe.confirmPayment({
      elements,
      confirmParams: { return_url: returnUrl },
      // Only leave the page when the payment method needs it (3-D Secure, iDEAL, …)
      redirect: 'if_required',
    })

    if (result.error) {
      setError(result.error.message ?? t('failed'))
      setSubmitting(false)
      return
    }

    onCompleted(result.paymentIntent.id)
  }

  return (
    <form onSubmit={submit} className="grid gap-5">
      <PaymentElement options={{ layout: 'tabs' }} />
      {error && <p className="text-sm text-destructive">{error}</p>}
      <Button
        type="submit"
        disabled={!stripe || submitting}
        className="h-11 rounded-full"
      >
        {submitting && <Spinner />}
        {t('payAmount', { amount })}
      </Button>
    </form>
  )
}

interface StripeSetupProps {
  clientSecret: string
  publishableKey: string
  returnUrl: string
  /** Called when the method was confirmed without leaving the page; receives the SetupIntent ID. */
  onCompleted: (setupIntentId: string) => void | Promise<void>
}

/** Save a payment method for later (Stripe SetupIntent). */
export function StripeSetup(props: StripeSetupProps) {
  const appearance = useMemo(() => themeAppearance(), [])

  return (
    <Elements
      stripe={getStripe(props.publishableKey)}
      options={{
        clientSecret: props.clientSecret,
        appearance,
        fonts: STRIPE_FONTS,
      }}
    >
      <StripeSetupForm {...props} />
    </Elements>
  )
}

function StripeSetupForm({ returnUrl, onCompleted }: StripeSetupProps) {
  const t = useTranslations()
  const stripe = useStripe()
  const elements = useElements()
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const submit = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!stripe || !elements) return

    setSubmitting(true)
    setError(null)

    const result = await stripe.confirmSetup({
      elements,
      confirmParams: { return_url: returnUrl },
      redirect: 'if_required',
    })

    if (result.error) {
      setError(result.error.message ?? t('account.paymentMethods.returnFailed'))
      setSubmitting(false)
      return
    }

    await onCompleted(result.setupIntent.id)
    setSubmitting(false)
  }

  return (
    <form onSubmit={submit} className="grid gap-5">
      <PaymentElement options={{ layout: 'tabs' }} />
      {error && <p className="text-sm text-destructive">{error}</p>}
      <Button
        type="submit"
        disabled={!stripe || submitting}
        className="h-11 rounded-full"
      >
        {submitting && <Spinner />}
        {t('account.paymentMethods.save')}
      </Button>
    </form>
  )
}
