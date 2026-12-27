import type { ReactNode } from "react";
import { useId } from "react";

export const Field = ({
  children,
  disabled,
  error,
  help,
  label,
  onChange,
  placeholder,
  type = "text",
  value,
}: {
  children?: ReactNode;
  disabled?: boolean;
  error?: string;
  help?: string;
  label: string;
  onChange: (value: string) => void;
  placeholder?: string;
  type?: string;
  value: string;
}) => {
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <div className="field-row">
        <input
          aria-describedby={error || help ? `${id}-note` : undefined}
          aria-invalid={error ? true : undefined}
          autoComplete={type === "password" ? "new-password" : "off"}
          disabled={disabled}
          id={id}
          inputMode={type === "number" ? "numeric" : undefined}
          onChange={(event) => onChange(event.target.value)}
          placeholder={placeholder}
          spellCheck={false}
          type={type === "password" || type === "email" ? type : "text"}
          value={value}
        />
        {children}
      </div>
      {(error || help) && (
        <p className={error ? "note error" : "note"} id={`${id}-note`}>
          {error ?? help}
        </p>
      )}
    </div>
  );
};

export const Choice = ({
  checked,
  children,
  disabled,
  label,
  name,
  onSelect,
}: {
  checked: boolean;
  children?: ReactNode;
  disabled?: boolean;
  label: string;
  name: string;
  onSelect: () => void;
}) => (
  <label className={disabled ? "choice disabled" : "choice"}>
    <input
      checked={checked}
      disabled={disabled}
      name={name}
      onChange={onSelect}
      type="radio"
    />
    <span>
      <strong>{label}</strong>
      {children && <span className="note">{children}</span>}
    </span>
  </label>
);
