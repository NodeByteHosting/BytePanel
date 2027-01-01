/** Result of a server action backing a form (used with React's useActionState). */
export interface FormState {
  /** Form-level error, shown in an alert above the fields. */
  error?: string
  /** First error message per field, keyed by the input's name. */
  fieldErrors?: Record<string, string>
  /** Success message, for forms that stay on the page. */
  success?: string
  /** Submitted values to restore after a failed submit (never passwords). */
  values?: Record<string, string>
}

export const initialFormState: FormState = {}
